package ffmpeg

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"audiobook-prep/internal/config"
)

const (
	normalizationFilter = "highpass=f=80,dynaudnorm=f=300:g=21:p=0.9:m=6:r=0.22:s=5"
	limiterFilter       = "alimiter=level_in=1:level_out=1:limit=0.95:attack=5:release=50"
)

// ParseSpeed разбирает скорость из текстового поля. Допускаются точка и запятая.
func ParseSpeed(raw string) (float64, error) {
	value := strings.ReplaceAll(strings.TrimSpace(raw), ",", ".")
	if value == "" {
		return 0, fmt.Errorf("скорость не задана")
	}

	speed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("скорость должна быть числом: %w", err)
	}
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed < 0.5 || speed > 2.0 {
		return 0, fmt.Errorf("скорость должна находиться в диапазоне от 0,5 до 2,0")
	}
	return speed, nil
}

// BuildFilterChain собирает цепочку фильтров в строго заданном порядке.
// Настройки должны быть предварительно проверены через Settings.Validate.
func BuildFilterChain(settings config.Settings) string {
	filters := make([]string, 0, 4)
	if settings.Normalize {
		filters = append(filters, normalizationFilter)
	}
	if settings.SpeedEnabled && math.Abs(settings.Speed-1.0) > 1e-6 {
		filters = append(filters, "atempo="+strconv.FormatFloat(settings.Speed, 'f', -1, 64))
	}
	if settings.GainEnabled && settings.GainDB != 0 {
		filters = append(filters, fmt.Sprintf("volume=%ddB", settings.GainDB))
	}
	if settings.GainEnabled && settings.GainDB > 0 {
		filters = append(filters, limiterFilter)
	}
	return strings.Join(filters, ",")
}

// BuildFilterArgs возвращает аргументы для параметра -af.
func BuildFilterArgs(settings config.Settings) []string {
	chain := BuildFilterChain(settings)
	if chain == "" {
		return nil
	}
	return []string{"-af", chain}
}

// BuildEncodingArgs возвращает аргументы кодирования в MP3.
func BuildEncodingArgs(settings config.Settings) []string {
	args := []string{"-c:a", "libmp3lame"}
	if !settings.CompressEnabled {
		return append(args, "-q:a", "2")
	}

	channels := 2
	if settings.Mono {
		channels = 1
	}
	return append(args,
		"-b:a", strconv.Itoa(settings.BitrateKbps)+"k",
		"-ac", strconv.Itoa(channels),
	)
}
