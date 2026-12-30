//go:build !windows

package ffmpeg

import (
	"errors"
	"os/exec"
	"syscall"
)

// configureProcess запускает FFmpeg в отдельной группе процессов.
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killProcess завершает всю группу процессов FFmpeg.
func killProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}
