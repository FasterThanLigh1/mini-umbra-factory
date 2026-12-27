// Package awake keeps the Mac from going to sleep.
package awake

import (
	"os"
	"os/exec"
	"strconv"
)

// Hold keeps the Mac awake until release is called or the app ends, even by a crash. The display can
// still turn off. It cannot prevent the sleep that follows a closed lid.
func Hold() (release func(), err error) {
	cmd := exec.Command("/usr/bin/caffeinate", "-i", "-s", "-w", strconv.Itoa(os.Getpid()))
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return func() {
		// Both fail only when caffeinate has already ended, which is what release wants.
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}, nil
}
