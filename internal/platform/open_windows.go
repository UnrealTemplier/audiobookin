//go:build windows

package platform

import (
	"fmt"
	"os/exec"
	"strings"
)

// OpenFolder открывает каталог средствами операционной системы.
func OpenFolder(path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("путь к папке не задан")
	}
	if err := exec.Command("explorer.exe", path).Run(); err != nil {
		return fmt.Errorf("не удалось открыть папку %q: %w", path, err)
	}
	return nil
}
