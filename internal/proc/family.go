package proc

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const (
	markerName = "UMBRA_FACTORY_RUN"
	zombie     = 5
)

// family finds the processes that come from one child. Its own process group is not enough:
// Claude Code gives every shell command a new session, and a background server then outlives both.
//
// Two signs are combined. Groups are followed while the child runs, which misses a process that leaves
// between two scans. The marker in the environment stays, but macOS hides it for its own programs.
type family struct {
	groups map[int]bool
	marker string
	// onlyGroup leaves processes alone that moved to a group of their own.
	onlyGroup bool
}

func newFamily(onlyGroup bool) *family {
	f := &family{groups: map[int]bool{}, onlyGroup: onlyGroup}
	if !onlyGroup {
		f.marker = markerName + "=" + rand.Text()
	}
	return f
}

// scan adds the groups of new descendants and forgets the groups that have ended,
// as their numbers can be used again. It reports whether any process is left.
func (f *family) scan() (bool, error) {
	all, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Geteuid())
	if err != nil {
		return false, err
	}
	members := map[int32]bool{}
	alive := map[int]bool{}
	for grown := true; grown; {
		grown = false
		for i := range all {
			pid, group := all[i].Proc.P_pid, int(all[i].Eproc.Pgid)
			if members[pid] || all[i].Proc.P_stat == zombie {
				continue
			}
			if f.groups[group] || !f.onlyGroup && members[all[i].Eproc.Ppid] {
				members[pid], f.groups[group], alive[group] = true, true, true
				grown = true
			}
		}
	}
	f.groups = alive
	return len(alive) > 0, nil
}

// findMarked adds the groups of processes that inherited the marker.
func (f *family) findMarked() error {
	if f.marker == "" {
		return nil
	}
	all, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Geteuid())
	if err != nil {
		return err
	}
	for i := range all {
		// This fails for processes that have just ended.
		args, err := unix.SysctlRaw("kern.procargs2", int(all[i].Proc.P_pid))
		if err == nil && bytes.Contains(args, []byte(f.marker)) {
			f.groups[int(all[i].Eproc.Pgid)] = true
		}
	}
	return nil
}

// end asks every process in the family to end and forces the ones that do not.
func (f *family) end(grace time.Duration) error {
	if err := f.findMarked(); err != nil {
		return err
	}
	for _, step := range []struct {
		signal syscall.Signal
		wait   time.Duration
	}{{syscall.SIGTERM, grace}, {syscall.SIGKILL, killWait}} {
		alive, err := f.scan()
		if !alive || err != nil {
			return err
		}
		f.signal(step.signal)
		for deadline := time.Now().Add(step.wait); time.Now().Before(deadline); time.Sleep(pollInterval) {
			if alive, err = f.scan(); !alive || err != nil {
				return err
			}
		}
	}
	return errors.New("some processes could not be stopped")
}

func (f *family) signal(signal syscall.Signal) {
	for group := range f.groups {
		// Zero and one mean other things to kill than a single group.
		if group > 1 {
			// A group that has ended in the meantime is what we want.
			_ = syscall.Kill(-group, signal)
		}
	}
}
