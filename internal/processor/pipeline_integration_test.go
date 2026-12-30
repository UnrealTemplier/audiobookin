//go:build integration

package processor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"audiobook-prep/internal/config"
	"audiobook-prep/internal/ffmpeg"
	"go.senan.xyz/taglib"
)

func integrationBinary(t *testing.T) string {
	t.Helper()
	binary, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg не установлен в системе")
	}
	return binary
}

func makeIntegrationWAV(t *testing.T, binary, path string, durationSeconds int) {
	t.Helper()
	expression := "aevalsrc=0.2*sin(2*PI*440*t)*if(lt(mod(t\\,4)\\,1)\\,0\\,1):s=8000:d=" + strconv.Itoa(durationSeconds)
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", expression,
		"-c:a", "pcm_s16le", path,
	}
	if err := ffmpeg.Run(context.Background(), binary, args, nil); err != nil {
		t.Fatalf("не удалось синтезировать WAV: %v", err)
	}
}

func integrationOptions(inputPath string) config.ProcessOptions {
	settings := config.DefaultSettings()
	settings.CompressEnabled = true
	settings.BitrateKbps = 64
	settings.Mono = true
	settings.Normalize = true
	settings.GainEnabled = true
	settings.GainDB = 3
	settings.SpeedEnabled = true
	settings.Speed = 1.25
	settings.SplitEnabled = true
	settings.SplitMinutes = 1
	settings.NumberPrefix = true
	return config.ProcessOptions{InputPath: inputPath, Settings: settings}
}

func TestPipelineIntegration(t *testing.T) {
	binary := integrationBinary(t)
	root := t.TempDir()
	inputPath := filepath.Join(root, "Книга.wav")
	// Длительность выбрана так, чтобы после ускорения осталось две
	// полноценные части и конвейер действительно проверял нарезку.
	makeIntegrationWAV(t, binary, inputPath, 160)
	original, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("не удалось прочитать исходный WAV: %v", err)
	}

	var events []config.ProgressEvent
	pipeline := Pipeline{
		BinaryPath: binary,
		OnProgress: func(event config.ProgressEvent) {
			events = append(events, event)
		},
	}
	if err := pipeline.Run(context.Background(), integrationOptions(inputPath)); err != nil {
		t.Fatalf("pipeline.Run вернул ошибку: %v", err)
	}

	outputDir := filepath.Join(root, OutputFolderName)
	entries, err := os.ReadDir(outputDir)
	if err != nil {
		t.Fatalf("не удалось прочитать каталог результатов: %v", err)
	}
	var outputs []string
	for _, entry := range entries {
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".processing-") {
				t.Fatalf("временный каталог не был очищен: %s", entry.Name())
			}
			continue
		}
		if strings.EqualFold(filepath.Ext(entry.Name()), ".mp3") {
			outputs = append(outputs, filepath.Join(outputDir, entry.Name()))
		}
	}
	sort.Slice(outputs, func(i, j int) bool {
		return NaturalLess(outputs[i], outputs[j])
	})
	if len(outputs) < 2 {
		t.Fatalf("ожидалось несколько выходных частей, получено %d", len(outputs))
	}

	unchanged, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatalf("не удалось повторно прочитать исходный WAV: %v", err)
	}
	if !bytes.Equal(original, unchanged) {
		t.Fatal("исходный WAV был изменён")
	}

	for index, path := range outputs {
		properties, err := taglib.ReadProperties(path)
		if err != nil {
			t.Fatalf("не удалось прочитать свойства %q: %v", path, err)
		}
		if properties.Channels != 1 {
			t.Errorf("число каналов файла %q: получено %d, ожидается 1", path, properties.Channels)
		}
		if properties.BitRate < 56 || properties.BitRate > 72 {
			t.Errorf("битрейт файла %q: получено %d кбит/с, ожидается около 64", path, properties.BitRate)
		}
		tags, err := taglib.ReadTags(path)
		if err != nil {
			t.Fatalf("не удалось прочитать теги %q: %v", path, err)
		}
		wantTrack := fmt.Sprintf("%d/%d", index+1, len(outputs))
		gotTrack := tags[taglib.TrackNumber]
		if len(gotTrack) != 1 || gotTrack[0] != wantTrack {
			t.Errorf("TRACKNUMBER файла %q: получено %v, ожидается %q", path, gotTrack, wantTrack)
		}
	}

	if len(events) == 0 || !events[len(events)-1].Done {
		t.Fatal("конечное событие с признаком завершения не получено")
	}
	last := events[len(events)-1]
	if last.Percent != 100 || last.OutputDir != outputDir {
		t.Fatalf("неверное конечное событие: %#v", last)
	}
}

func TestPipelineIntegrationCancellation(t *testing.T) {
	binary := integrationBinary(t)
	root := t.TempDir()
	inputPath := filepath.Join(root, "Отмена.wav")
	makeIntegrationWAV(t, binary, inputPath, 120)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pipeline := Pipeline{BinaryPath: binary}
	pipeline.OnProgress = func(event config.ProgressEvent) {
		if strings.Contains(event.Stage, "Обрабатываю файл") && event.Percent > 0 {
			cancel()
		}
	}
	err := pipeline.Run(ctx, integrationOptions(inputPath))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ожидалась отмена контекста, получена ошибка: %v", err)
	}

	outputDir := filepath.Join(root, OutputFolderName)
	entries, readErr := os.ReadDir(outputDir)
	if readErr != nil {
		t.Fatalf("не удалось прочитать каталог после отмены: %v", readErr)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".processing-") {
			t.Fatalf("временный каталог остался после отмены: %s", entry.Name())
		}
	}
	if _, statErr := os.Stat(inputPath); statErr != nil {
		t.Fatalf("исходный файл исчез после отмены: %v", statErr)
	}
}

func TestPipelineBatchIntegration(t *testing.T) {
	binary := integrationBinary(t)
	root := t.TempDir()
	for _, name := range []string{"Глава 10.wav", "Глава 2.wav"} {
		makeIntegrationWAV(t, binary, filepath.Join(root, name), 5)
	}

	opts := integrationOptions(root)
	opts.SplitEnabled = false
	opts.SpeedEnabled = false
	opts.NumberPrefix = false
	pipeline := Pipeline{BinaryPath: binary}
	if err := pipeline.Run(context.Background(), opts); err != nil {
		t.Fatalf("пакетная обработка вернула ошибку: %v", err)
	}

	info, err := InspectPathWithBinary(root, binary)
	if err != nil {
		t.Fatalf("не удалось описать исходную папку: %v", err)
	}
	if info.FileCount != 2 || info.FirstFileName != "Глава 2.wav" || info.DurationSeconds <= 0 {
		t.Fatalf("неверное описание папки: %#v", info)
	}

	outputDir := filepath.Join(root, OutputFolderName)
	expected := []string{
		filepath.Join(outputDir, "Глава 2.mp3"),
		filepath.Join(outputDir, "Глава 10.mp3"),
	}
	for index, path := range expected {
		tags, err := taglib.ReadTags(path)
		if err != nil {
			t.Fatalf("не удалось прочитать теги файла %q: %v", path, err)
		}
		wantTrack := fmt.Sprintf("%d/2", index+1)
		gotTrack := tags[taglib.TrackNumber]
		if len(gotTrack) != 1 || gotTrack[0] != wantTrack {
			t.Errorf("TRACKNUMBER файла %q: получено %v, ожидается %q", path, gotTrack, wantTrack)
		}
	}
}
