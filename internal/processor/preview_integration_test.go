//go:build integration

package processor

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"audiobook-prep/internal/ffmpeg"
	"go.senan.xyz/taglib"
)

func TestPreviewIntegration(t *testing.T) {
	binary := integrationBinary(t)
	root := t.TempDir()
	inputPath := filepath.Join(root, "Предпросмотр.wav")
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=45",
		"-c:a", "pcm_s16le", inputPath,
	}
	if err := ffmpeg.Run(context.Background(), binary, args, nil); err != nil {
		t.Fatalf("не удалось синтезировать WAV для предпросмотра: %v", err)
	}

	opts := integrationOptions(inputPath)
	preview := Preview{BinaryPath: binary}
	result, err := preview.Generate(context.Background(), opts, 10)
	if err != nil {
		t.Fatalf("предпросмотр вернул ошибку: %v", err)
	}
	if result.OriginalBase64 == "" || result.ProcessedBase64 == "" {
		t.Fatal("один из вариантов предпросмотра не содержит данных")
	}
	if result.ActualPosition != 10 {
		t.Errorf("фактическая позиция: получено %v, ожидается 10", result.ActualPosition)
	}
	if result.EffectiveSpeed != 1.25 {
		t.Errorf("эффективная скорость: получено %v, ожидается 1.25", result.EffectiveSpeed)
	}

	original := decodePreviewBase64(t, result.OriginalBase64)
	processed := decodePreviewBase64(t, result.ProcessedBase64)
	originalPath := filepath.Join(root, "original-preview.mp3")
	processedPath := filepath.Join(root, "processed-preview.mp3")
	if err := os.WriteFile(originalPath, original, 0o600); err != nil {
		t.Fatalf("не удалось сохранить оригинальный отрывок: %v", err)
	}
	if err := os.WriteFile(processedPath, processed, 0o600); err != nil {
		t.Fatalf("не удалось сохранить обработанный отрывок: %v", err)
	}

	originalProperties, err := taglib.ReadProperties(originalPath)
	if err != nil {
		t.Fatalf("оригинальный отрывок не является валидным MP3: %v", err)
	}
	if originalProperties.BitRate < 120 || originalProperties.BitRate > 136 {
		t.Errorf("битрейт оригинального отрывка: получено %d, ожидается около 128 кбит/с", originalProperties.BitRate)
	}

	processedProperties, err := taglib.ReadProperties(processedPath)
	if err != nil {
		t.Fatalf("обработанный отрывок не является валидным MP3: %v", err)
	}
	if processedProperties.Channels != 1 {
		t.Errorf("число каналов обработанного отрывка: получено %d, ожидается 1", processedProperties.Channels)
	}
	if processedProperties.BitRate < 56 || processedProperties.BitRate > 72 {
		t.Errorf("битрейт обработанного отрывка: получено %d, ожидается около 64 кбит/с", processedProperties.BitRate)
	}
}

func decodePreviewBase64(t *testing.T, encoded string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("не удалось декодировать Base64 отрывка: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("декодированный отрывок пуст")
	}
	return data
}
