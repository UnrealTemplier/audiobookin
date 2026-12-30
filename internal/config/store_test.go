package config

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDefaultSettings(t *testing.T) {
	want := Settings{
		CompressEnabled: true,
		BitrateKbps:     64,
		Mono:            true,
		Normalize:       true,
		GainEnabled:     true,
		GainDB:          0,
		SpeedEnabled:    false,
		Speed:           1.25,
		SplitEnabled:    true,
		SplitMinutes:    20,
		NumberPrefix:    true,
	}
	if got := DefaultSettings(); got != want {
		t.Fatalf("настройки по умолчанию: получено %+v, ожидается %+v", got, want)
	}
	if err := want.Validate(); err != nil {
		t.Fatalf("значения по умолчанию не проходят валидацию: %v", err)
	}
}

func TestValidateBoundaries(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Settings)
		wantErr bool
	}{
		{
			name: "минимальные допустимые значения",
			change: func(s *Settings) {
				s.BitrateKbps = 32
				s.GainDB = -12
				s.Speed = 0.5
				s.SplitMinutes = 1
			},
		},
		{
			name: "максимальные допустимые значения",
			change: func(s *Settings) {
				s.BitrateKbps = 128
				s.GainDB = 12
				s.Speed = 2.0
				s.SplitMinutes = 180
			},
		},
		{
			name: "недопустимый битрейт",
			change: func(s *Settings) {
				s.BitrateKbps = 100
			},
			wantErr: true,
		},
		{
			name: "слишком маленькое усиление",
			change: func(s *Settings) {
				s.GainDB = -13
			},
			wantErr: true,
		},
		{
			name: "слишком большое усиление",
			change: func(s *Settings) {
				s.GainDB = 13
			},
			wantErr: true,
		},
		{
			name: "скорость меньше минимума",
			change: func(s *Settings) {
				s.Speed = 0.49
			},
			wantErr: true,
		},
		{
			name: "скорость больше максимума",
			change: func(s *Settings) {
				s.Speed = 2.01
			},
			wantErr: true,
		},
		{
			name: "нечисловая скорость",
			change: func(s *Settings) {
				s.Speed = math.NaN()
			},
			wantErr: true,
		},
		{
			name: "бесконечная скорость",
			change: func(s *Settings) {
				s.Speed = math.Inf(1)
			},
			wantErr: true,
		},
		{
			name: "нулевая длительность части",
			change: func(s *Settings) {
				s.SplitMinutes = 0
			},
			wantErr: true,
		},
		{
			name: "слишком длинная часть",
			change: func(s *Settings) {
				s.SplitMinutes = 181
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings := DefaultSettings()
			test.change(&settings)
			err := settings.Validate()
			if test.wantErr && err == nil {
				t.Fatal("ожидалась ошибка валидации")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("неожиданная ошибка валидации: %v", err)
			}
		})
	}
}

func TestSaveAndLoadSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), configDirectory, configFileName)
	want := DefaultSettings()
	want.CompressEnabled = false
	want.BitrateKbps = 96
	want.Mono = false
	want.Normalize = false
	want.GainEnabled = false
	want.GainDB = -12
	want.SpeedEnabled = true
	want.Speed = 0.5
	want.SplitEnabled = false
	want.SplitMinutes = 180
	want.NumberPrefix = false

	if err := saveSettings(path, want); err != nil {
		t.Fatalf("не удалось сохранить настройки: %v", err)
	}
	got, err := loadSettings(path)
	if err != nil {
		t.Fatalf("не удалось загрузить настройки: %v", err)
	}
	if got != want {
		t.Fatalf("загруженные настройки: получено %+v, ожидается %+v", got, want)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("не удалось прочитать сохранённый файл: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("сохранённый файл содержит повреждённый JSON: %v", err)
	}
	if _, found := fields["inputPath"]; found {
		t.Fatal("путь к исходнику не должен сохраняться в настройках")
	}

	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatalf("не удалось проверить каталог настроек: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".settings-") {
			t.Fatalf("остался временный файл настроек: %s", entry.Name())
		}
	}
}

func TestSaveSettingsReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), configDirectory, configFileName)
	first := DefaultSettings()
	if err := saveSettings(path, first); err != nil {
		t.Fatalf("не удалось сохранить первые настройки: %v", err)
	}

	second := first
	second.GainDB = 12
	second.Speed = 2.0
	if err := saveSettings(path, second); err != nil {
		t.Fatalf("не удалось заменить настройки: %v", err)
	}
	got, err := loadSettings(path)
	if err != nil {
		t.Fatalf("не удалось загрузить заменённые настройки: %v", err)
	}
	if got != second {
		t.Fatalf("после замены получено %+v, ожидается %+v", got, second)
	}
}

func TestLoadSettingsFallsBackToDefaults(t *testing.T) {
	t.Run("отсутствующий файл", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), configDirectory, configFileName)
		got, err := loadSettings(path)
		if err != nil {
			t.Fatalf("отсутствующий файл не должен вызывать ошибку: %v", err)
		}
		if got != DefaultSettings() {
			t.Fatalf("получены настройки %+v вместо значений по умолчанию", got)
		}
	})

	t.Run("повреждённый JSON", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), configDirectory, configFileName)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("не удалось создать каталог: %v", err)
		}
		if err := os.WriteFile(path, []byte("{повреждённый JSON"), 0o600); err != nil {
			t.Fatalf("не удалось записать повреждённый файл: %v", err)
		}
		got, err := loadSettings(path)
		if err != nil {
			t.Fatalf("повреждённый файл не должен вызывать ошибку: %v", err)
		}
		if got != DefaultSettings() {
			t.Fatalf("получены настройки %+v вместо значений по умолчанию", got)
		}
	})

	t.Run("недопустимые значения", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), configDirectory, configFileName)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("не удалось создать каталог: %v", err)
		}
		invalid := DefaultSettings()
		invalid.BitrateKbps = 100
		data, err := json.Marshal(invalid)
		if err != nil {
			t.Fatalf("не удалось подготовить тестовые настройки: %v", err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatalf("не удалось записать тестовые настройки: %v", err)
		}
		got, err := loadSettings(path)
		if err != nil {
			t.Fatalf("недопустимые значения не должны вызывать ошибку загрузки: %v", err)
		}
		if got != DefaultSettings() {
			t.Fatalf("получены настройки %+v вместо значений по умолчанию", got)
		}
	})
}

func TestSaveSettingsRejectsInvalidValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), configDirectory, configFileName)
	settings := DefaultSettings()
	settings.GainDB = 13
	if err := saveSettings(path, settings); err == nil {
		t.Fatal("ожидалась ошибка при сохранении недопустимых значений")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("файл настроек создан, хотя валидация должна была завершиться ошибкой")
	}
}

func TestPublicStoreUsesUserConfigDir(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("проверка каталогов пользователя поддерживает Linux и Windows")
	}

	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("AppData", root)
	want := DefaultSettings()
	want.GainDB = 3
	if err := SaveSettings(want); err != nil {
		t.Fatalf("не удалось сохранить настройки через публичный API: %v", err)
	}
	got, err := LoadSettings()
	if err != nil {
		t.Fatalf("не удалось загрузить настройки через публичный API: %v", err)
	}
	if got != want {
		t.Fatalf("получено %+v, ожидается %+v", got, want)
	}
	path, err := settingsFilePath()
	if err != nil {
		t.Fatalf("не удалось получить путь к настройкам: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("файл настроек не найден по ожидаемому пути %s: %v", path, err)
	}
}
