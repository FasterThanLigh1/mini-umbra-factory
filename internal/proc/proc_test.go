package proc

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"umbra-factory/internal/fakecli"
)

func TestMain(m *testing.M) {
	fakecli.RunIfAsked()
	os.Exit(m.Run())
}

// output is a buffer that tests can read while the process still writes.
type output struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.Write(p)
}

func (o *output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.buf.String()
}

func fake(t *testing.T, out *output, steps ...string) Command {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakecli.Script, strings.Join(steps, "\n"))
	return Command{Path: self, Stdout: out, Grace: 300 * time.Millisecond}
}

func childPID(t *testing.T, out *output) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for line := range strings.Lines(out.String()) {
			if pid, ok := strings.CutPrefix(line, "child "); ok && strings.HasSuffix(pid, "\n") {
				n, err := strconv.Atoi(strings.TrimSpace(pid))
				if err != nil {
					t.Fatal(err)
				}
				return n
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no child was started, output: %q", out.String())
	return 0
}

// assertGone allows a moment for launchd to collect an orphan that has already ended.
func assertGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still running", pid)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestExitCodeAndOutput(t *testing.T) {
	var out, errOut output
	c := fake(t, &out, "print one", "warn problem", "stdin", "exit 3")
	c.Stdin, c.Stderr = "from stdin", &errOut
	code, err := Run(context.Background(), c)
	if err != nil || code != 3 {
		t.Errorf("got %d, %v, want 3", code, err)
	}
	if out.String() != "one\nfrom stdin" || errOut.String() != "problem\n" {
		t.Errorf("got stdout %q, stderr %q", out.String(), errOut.String())
	}
}

func TestStderrJoinsStdout(t *testing.T) {
	var out output
	if _, err := Run(context.Background(), fake(t, &out, "print a", "warn b", "print c")); err != nil {
		t.Fatal(err)
	}
	if out.String() != "a\nb\nc\n" {
		t.Errorf("got %q", out.String())
	}
}

func TestOutputIsStreamed(t *testing.T) {
	var out output
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	c := fake(t, &out, "print early", "hang")
	go func() {
		_, err := Run(ctx, c)
		done <- err
	}()
	deadline := time.Now().Add(10 * time.Second)
	for out.String() == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if out.String() != "early\n" {
		t.Errorf("got %q while running", out.String())
	}
	stop()
	if err := <-done; !errors.Is(err, ErrStopped) {
		t.Errorf("got %v, want ErrStopped", err)
	}
}

func TestInputThatIsNotRead(t *testing.T) {
	c := fake(t, &output{}, "exit 0")
	c.Stdin = strings.Repeat("x", 1<<20)
	if code, err := Run(context.Background(), c); err != nil || code != 0 {
		t.Errorf("got %d, %v", code, err)
	}
}

func TestDoesNotStart(t *testing.T) {
	_, err := Run(context.Background(), Command{Path: "/no/such/program", Stdin: "x", Stdout: &output{}})
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("got %v, want os.ErrNotExist", err)
	}

	ctx, stop := context.WithCancel(context.Background())
	stop()
	var out output
	if _, err := Run(ctx, fake(t, &out, "print ran")); !errors.Is(err, ErrStopped) || out.String() != "" {
		t.Errorf("got %v and output %q, want ErrStopped and none", err, out.String())
	}
}

func TestStopEndsChildren(t *testing.T) {
	for name, steps := range map[string][]string{
		"normal":                  {"spawn", "hang"},
		"process ignores SIGTERM": {"ignore-term", "spawn", "hang"},
		"child ignores SIGTERM":   {"spawn-stubborn", "hang"},
	} {
		t.Run(name, func(t *testing.T) {
			var out output
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			done := make(chan error, 1)
			c := fake(t, &out, steps...)
			go func() {
				_, err := Run(ctx, c)
				done <- err
			}()
			child := childPID(t, &out)
			start := time.Now()
			stop()
			if err := <-done; !errors.Is(err, ErrStopped) {
				t.Errorf("got %v, want ErrStopped", err)
			}
			if took := time.Since(start); took > 3*time.Second {
				t.Errorf("stopping took %v", took)
			}
			assertGone(t, child)
		})
	}
}

func TestTimeout(t *testing.T) {
	var out output
	c := fake(t, &out, "spawn", "hang")
	c.Timeout = time.Second
	if _, err := Run(context.Background(), c); !errors.Is(err, ErrTimedOut) {
		t.Errorf("got %v, want ErrTimedOut", err)
	}
	assertGone(t, childPID(t, &out))
}

func TestLeftOverChildIsStopped(t *testing.T) {
	for _, spawn := range []string{"spawn", "spawn-stubborn"} {
		t.Run(spawn, func(t *testing.T) {
			var out output
			code, err := Run(context.Background(), fake(t, &out, spawn, "sleep 1s", "exit 4"))
			if err != nil || code != 4 {
				t.Errorf("got %d, %v, want 4", code, err)
			}
			assertGone(t, childPID(t, &out))
		})
	}
}

// The parent ends at once, so only the marker in the environment can lead to the child.
func TestDetachedChildIsFoundByItsMarker(t *testing.T) {
	var out output
	if _, err := Run(context.Background(), fake(t, &out, "spawn-detached", "exit 0")); err != nil {
		t.Fatal(err)
	}
	assertGone(t, childPID(t, &out))
}

// macOS hides the environment of its own programs, so only following the parent can lead to the child.
func TestDetachedSystemProgramIsFollowed(t *testing.T) {
	var out output
	script := `use POSIX; $| = 1; if (my $pid = fork) { print "child $pid\n"; sleep 1; exit } POSIX::setsid(); exec "/bin/sleep", "60"`
	c := Command{Path: "/usr/bin/perl", Args: []string{"-e", script}, Stdout: &out, Grace: 300 * time.Millisecond}
	if _, err := Run(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	assertGone(t, childPID(t, &out))
}

func TestLeaveDetached(t *testing.T) {
	var out output
	c := fake(t, &out, "spawn", "spawn-detached", "sleep 1s")
	c.LeaveDetached = true
	if _, err := Run(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	var alive []int
	for line := range strings.Lines(out.String()) {
		pid, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "child ")))
		if err != nil {
			t.Fatal(err)
		}
		if syscall.Kill(pid, 0) == nil {
			alive = append(alive, pid)
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	if len(alive) != 1 {
		t.Errorf("%d children are alive, want the detached one only; output %q", len(alive), out.String())
	}
}

func BenchmarkScan(b *testing.B) {
	f := newFamily(false)
	for b.Loop() {
		f.groups[os.Getpid()] = true
		if _, err := f.scan(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFindMarked(b *testing.B) {
	f := newFamily(false)
	for b.Loop() {
		if err := f.findMarked(); err != nil {
			b.Fatal(err)
		}
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestOutputError(t *testing.T) {
	c := fake(t, nil, "stdin")
	c.Stdin, c.Stdout = strings.Repeat("x", 1<<20), brokenWriter{}
	if _, err := Run(context.Background(), c); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Errorf("got %v, want the write error", err)
	}
}
