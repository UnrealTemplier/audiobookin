package config

import (
	"fmt"
	"math"
)

// Settings содержит сохраняемые настройки обработки аудиокниги.
type Settings struct {
	CompressEnabled bool    `json:"compressEnabled"`
	BitrateKbps     int     `json:"bitrateKbps"`
	Mono            bool    `json:"mono"`
	Normalize       bool    `json:"normalize"`
	GainEnabled     bool    `json:"gainEnabled"`
	GainDB          int     `json:"gainDB"`
	SpeedEnabled    bool    `json:"speedEnabled"`
	Speed           float64 `json:"speed"`
	SplitEnabled    bool    `json:"splitEnabled"`
	SplitMinutes    int     `json:"splitMinutes"`
	NumberPrefix    bool    `json:"numberPrefix"`
}

// ProcessOptions объединяет путь к исходнику с настройками обработки.
type ProcessOptions struct {
	InputPath string `json:"inputPath"`
	Settings
}

// InputInfo описывает выбранный файл или каталог и его содержимое.
type InputInfo struct {
	InputPath       string  `json:"inputPath"`
	IsDir           bool    `json:"isDir"`
	FileCount       int     `json:"fileCount"`
	FirstFileName   string  `json:"firstFileName"`
	FirstFilePath   string  `json:"firstFilePath"`
	DurationSeconds float64 `json:"durationSeconds"`
	OutputDir       string  `json:"outputDir"`
}

// PreviewResult содержит два варианта пятнадцатисекундного отрывка.
type PreviewResult struct {
	OriginalBase64  string  `json:"originalBase64"`
	ProcessedBase64 string  `json:"processedBase64"`
	ActualPosition  float64 `json:"actualPosition"`
	EffectiveSpeed  float64 `json:"effectiveSpeed"`
}

// ProgressEvent передаёт состояние обработки в интерфейс.
type ProgressEvent struct {
	Stage       string  `json:"stage"`
	Percent     float64 `json:"percent"`
	CurrentFile int     `json:"currentFile"`
	TotalFiles  int     `json:"totalFiles"`
	Done        bool    `json:"done"`
	OutputDir   string  `json:"outputDir"`
	Error       string  `json:"error,omitempty"`
}

// DefaultSettings возвращает настройки, указанные в спецификации.
func DefaultSettings() Settings {
	return Settings{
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
}

// Validate проверяет допустимые значения всех сохраняемых параметров.
func (s Settings) Validate() error {
	switch s.BitrateKbps {
	case 32, 48, 64, 96, 128:
	default:
		return fmt.Errorf("битрейт должен быть 32, 48, 64, 96 или 128 кбит/с")
	}

	if s.GainDB < -12 || s.GainDB > 12 {
		return fmt.Errorf("усиление должно находиться в диапазоне от -12 до +12 дБ")
	}

	if math.IsNaN(s.Speed) || math.IsInf(s.Speed, 0) || s.Speed < 0.5 || s.Speed > 2.0 {
		return fmt.Errorf("скорость должна находиться в диапазоне от 0,5 до 2,0")
	}

	if s.SplitMinutes < 1 || s.SplitMinutes > 180 {
		return fmt.Errorf("длительность части должна быть целым числом от 1 до 180 минут")
	}

	return nil
}
