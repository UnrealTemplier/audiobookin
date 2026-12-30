package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	configDirectory = "AudioBookPrep"
	configFileName  = "settings.json"
)

// settingsFilePath возвращает путь к файлу настроек пользователя.
func settingsFilePath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("не удалось определить каталог конфигурации: %w", err)
	}
	return filepath.Join(configDir, configDirectory, configFileName), nil
}

// LoadSettings загружает сохранённые настройки или возвращает значения по умолчанию.
func LoadSettings() (Settings, error) {
	path, err := settingsFilePath()
	if err != nil {
		return Settings{}, err
	}
	return loadSettings(path)
}

// loadSettings читает файл настроек. Повреждённый файл не блокирует запуск приложения.
func loadSettings(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultSettings(), nil
		}
		return Settings{}, fmt.Errorf("не удалось прочитать файл настроек: %w", err)
	}

	settings := DefaultSettings()
	if err := json.Unmarshal(data, &settings); err != nil {
		return DefaultSettings(), nil
	}
	if err := settings.Validate(); err != nil {
		return DefaultSettings(), nil
	}
	return settings, nil
}

// SaveSettings проверяет и атомарно сохраняет настройки пользователя.
func SaveSettings(settings Settings) error {
	if err := settings.Validate(); err != nil {
		return fmt.Errorf("неверные настройки: %w", err)
	}

	path, err := settingsFilePath()
	if err != nil {
		return err
	}
	return saveSettings(path, settings)
}

// saveSettings записывает файл через временный файл и переименование.
func saveSettings(path string, settings Settings) error {
	if err := settings.Validate(); err != nil {
		return fmt.Errorf("неверные настройки: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("не удалось создать каталог настроек: %w", err)
	}

	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("не удалось подготовить настройки: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".settings-*.tmp")
	if err != nil {
		return fmt.Errorf("не удалось создать временный файл настроек: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("не удалось записать временный файл настроек: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("не удалось сохранить временный файл настроек: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("не удалось закрыть временный файл настроек: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("не удалось заменить файл настроек: %w", err)
	}
	return nil
}
