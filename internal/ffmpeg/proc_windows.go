//go:build windows

package ffmpeg

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// configureProcess скрывает окно консоли FFmpeg.
func configureProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

// killProcess принудительно завершает процесс FFmpeg.
func killProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	err := cmd.Process.Kill()
	if errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	return err
}
