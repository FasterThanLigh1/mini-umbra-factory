// Package fakecli lets a test program act as a coding CLI that behaves as badly as needed.
package fakecli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Script is the environment variable with the steps to act out, one per line:
//
//	print TEXT, warn TEXT   write a line to stdout or stderr
//	replay FILE             write a file to stdout
//	args, stdin, env NAME   report how the process was started
//	spawn                   start a child that prints "child PID" and then hangs
//	spawn-stubborn          the same, but the child ignores SIGTERM
//	spawn-detached          the same as spawn, but the child gets its own session
//	ignore-term             ignore SIGTERM from now on
//	sleep DURATION, hang    wait
//	exit CODE               end; the default is 0
const Script = "FAKE_CLI"

// RunIfAsked turns the current process into the fake CLI when Script is set, and then never returns.
// Call it at the start of TestMain, and use os.Executable as the path of the CLI.
func RunIfAsked() {
	script, asked := os.LookupEnv(Script)
	if !asked {
		return
	}
	for step := range strings.Lines(script) {
		name, arg, _ := strings.Cut(strings.TrimSpace(step), " ")
		if err := act(name, arg); err != nil {
			fmt.Fprintln(os.Stderr, "fakecli:", err)
			os.Exit(99)
		}
	}
	os.Exit(0)
}

func act(name, arg string) error {
	switch name {
	case "":
	case "print":
		fmt.Println(arg)
	case "warn":
		fmt.Fprintln(os.Stderr, arg)
	case "replay":
		data, err := os.ReadFile(arg)
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(data)
		return err
	case "args":
		return json.NewEncoder(os.Stdout).Encode(os.Args[1:])
	case "stdin":
		_, err := io.Copy(os.Stdout, os.Stdin)
		return err
	case "env":
		fmt.Println(os.Getenv(arg))
	case "spawn":
		return spawn("child\nhang", false)
	case "spawn-stubborn":
		return spawn("ignore-term\nchild\nhang", false)
	case "spawn-detached":
		return spawn("child\nhang", true)
	case "child":
		fmt.Println("child", os.Getpid())
	case "ignore-term":
		signal.Ignore(syscall.SIGTERM)
	case "sleep":
		d, err := time.ParseDuration(arg)
		if err != nil {
			return err
		}
		time.Sleep(d)
	case "hang":
		// Not forever, so that a failing test leaves nothing behind.
		time.Sleep(time.Minute)
	case "exit":
		code, err := strconv.Atoi(arg)
		if err != nil {
			return err
		}
		os.Exit(code)
	default:
		return fmt.Errorf("unknown step %q", name)
	}
	return nil
}

func spawn(script string, detached bool) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), Script+"="+script)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: detached}
	return cmd.Start()
}
