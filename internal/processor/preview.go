package processor

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"audiobook-prep/internal/config"
	"audiobook-prep/internal/ffmpeg"
)

const previewSourceSeconds = 15.0

// Preview генерирует отрывки для предпросмотра.
// BinaryPath можно оставить пустым, тогда будет использован встроенный FFmpeg.
type Preview struct {
	BinaryPath string
}

// Generate создаёт предпросмотр с встроенным FFmpeg.
func Generate(ctx context.Context, opts config.ProcessOptions, positionSec float64) (config.PreviewResult, error) {
	return GenerateWithBinary(ctx, opts, positionSec, "")
}

// Generate выполняет генерацию предпросмотра с указанным бинарником FFmpeg.
func (p *Preview) Generate(ctx context.Context, opts config.ProcessOptions, positionSec float64) (config.PreviewResult, error) {
	binaryPath := ""
	if p != nil {
		binaryPath = p.BinaryPath
	}
	return GenerateWithBinary(ctx, opts, positionSec, binaryPath)
}

// GenerateWithBinary создаёт два отрывка из одного фрагмента исходника.
// Позиция задаётся в секундах относительно исходного файла. Если до конца
// файла остаётся меньше 15 секунд, позиция сдвигается, чтобы отрывок был полным.
func GenerateWithBinary(ctx context.Context, opts config.ProcessOptions, positionSec float64, binaryPath string) (result config.PreviewResult, retErr error) {
	if ctx == nil {
		return config.PreviewResult{}, fmt.Errorf("контекст предпросмотра не задан")
	}
	if math.IsNaN(positionSec) || math.IsInf(positionSec, 0) || positionSec < 0 {
		return config.PreviewResult{}, fmt.Errorf("позиция предпросмотра должна быть неотрицательным числом")
	}
	if err := opts.Settings.Validate(); err != nil {
		return config.PreviewResult{}, err
	}

	files, err := CollectFiles(opts.InputPath)
	if err != nil {
		return config.PreviewResult{}, err
	}
	if len(files) == 0 {
		return config.PreviewResult{}, fmt.Errorf("для предпросмотра не найдено поддерживаемых аудиофайлов")
	}
	inputPath := files[0]

	if strings.TrimSpace(binaryPath) == "" {
		binaryPath, err = ffmpeg.EnsureBinary()
		if err != nil {
			return config.PreviewResult{}, fmt.Errorf("не удалось подготовить FFmpeg: %w", err)
		}
	}

	duration, err := ffmpeg.GetDuration(ctx, binaryPath, inputPath)
	if err != nil {
		return config.PreviewResult{}, fmt.Errorf("не удалось прочитать длительность для предпросмотра: %w", err)
	}

	actualPosition := positionSec
	lastFullPreviewPosition := math.Max(0, duration-previewSourceSeconds)
	if actualPosition > lastFullPreviewPosition {
		actualPosition = lastFullPreviewPosition
	}
	effectiveSpeed := 1.0
	if opts.SpeedEnabled {
		effectiveSpeed = opts.Speed
	}

	workDir, err := os.MkdirTemp("", "audiobook-preview-")
	if err != nil {
		return config.PreviewResult{}, fmt.Errorf("не удалось создать временный каталог для предпросмотра: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(workDir); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("не удалось очистить временные файлы предпросмотра: %w", err))
		}
	}()

	originalPath := filepath.Join(workDir, "original.mp3")
	originalArgs := previewBaseArgs(inputPath, actualPosition)
	originalArgs = append(originalArgs, "-c:a", "libmp3lame", "-b:a", "128k", originalPath)
	if err := ffmpeg.Run(ctx, binaryPath, originalArgs, nil); err != nil {
		return config.PreviewResult{}, fmt.Errorf("не удалось создать оригинальный отрывок: %w", err)
	}

	processedPath := filepath.Join(workDir, "processed.mp3")
	processedArgs := previewBaseArgs(inputPath, actualPosition)
	processedArgs = append(processedArgs, ffmpeg.BuildFilterArgs(opts.Settings)...)
	processedArgs = append(processedArgs, ffmpeg.BuildEncodingArgs(opts.Settings)...)
	processedArgs = append(processedArgs, processedPath)
	if err := ffmpeg.Run(ctx, binaryPath, processedArgs, nil); err != nil {
		return config.PreviewResult{}, fmt.Errorf("не удалось создать обработанный отрывок: %w", err)
	}

	originalBase64, err := readPreviewBase64(originalPath, "оригинальный")
	if err != nil {
		return config.PreviewResult{}, err
	}
	processedBase64, err := readPreviewBase64(processedPath, "обработанный")
	if err != nil {
		return config.PreviewResult{}, err
	}

	result = config.PreviewResult{
		OriginalBase64:  originalBase64,
		ProcessedBase64: processedBase64,
		ActualPosition:  actualPosition,
		EffectiveSpeed:  effectiveSpeed,
	}
	return result, nil
}

// previewBaseArgs использует один и тот же 15-секундный фрагмент исходника
// для обоих вариантов. Параметр -t стоит до -i, поэтому фильтр atempo не
// сокращает исходный фрагмент, а только меняет его скорость воспроизведения.
func previewBaseArgs(inputPath string, positionSec float64) []string {
	position := strconv.FormatFloat(positionSec, 'f', 6, 64)
	return []string{
		"-y",
		"-hide_banner",
		"-loglevel", "error",
		"-nostdin",
		"-ss", position,
		"-t", strconv.FormatFloat(previewSourceSeconds, 'f', -1, 64),
		"-i", inputPath,
		"-map", "0:a:0",
		"-vn",
		"-sn",
		"-dn",
	}
}

func readPreviewBase64(path, variant string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать %s отрывок: %w", variant, err)
	}
	if len(data) == 0 {
		return "", fmt.Errorf("%s отрывок пуст", variant)
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
