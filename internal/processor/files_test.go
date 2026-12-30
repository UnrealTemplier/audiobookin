package processor

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNaturalLess(t *testing.T) {
	if !NaturalLess("Глава 2.mp3", "Глава 10.mp3") {
		t.Fatal("номер 2 должен предшествовать номеру 10")
	}
	if NaturalLess("Глава 10.mp3", "Глава 2.mp3") {
		t.Fatal("обратный порядок номеров неверен")
	}
	if !NaturalLess("Файл 002.mp3", "Файл 10.mp3") {
		t.Fatal("ведущие нули не должны мешать естественной сортировке")
	}
}

func TestCollectFilesRecursivelySortsAndSkipsOutput(t *testing.T) {
	root := t.TempDir()
	paths := []string{
		filepath.Join(root, "Глава 10.mp3"),
		filepath.Join(root, "Глава 2.MP3"),
		filepath.Join(root, "Глава 1.wav"),
		filepath.Join(root, "Раздел", "Глава 3.flac"),
		filepath.Join(root, "Раздел", "notes.txt"),
		filepath.Join(root, OutputFolderName, "Глава 0.mp3"),
		filepath.Join(root, "Раздел", OutputFolderName, "Глава 4.mp3"),
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("не удалось создать каталог: %v", err)
		}
		if err := os.WriteFile(path, []byte("тест"), 0o600); err != nil {
			t.Fatalf("не удалось создать файл: %v", err)
		}
	}

	got, err := CollectFiles(root)
	if err != nil {
		t.Fatalf("CollectFiles вернул ошибку: %v", err)
	}
	want := []string{
		filepath.Join(root, "Глава 1.wav"),
		filepath.Join(root, "Глава 2.MP3"),
		filepath.Join(root, "Глава 10.mp3"),
		filepath.Join(root, "Раздел", "Глава 3.flac"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("файлы: получено %#v, ожидается %#v", got, want)
	}
}

func TestCollectFilesSingleAndUnsupported(t *testing.T) {
	root := t.TempDir()
	audioPath := filepath.Join(root, "Книга.WAV")
	if err := os.WriteFile(audioPath, []byte("тест"), 0o600); err != nil {
		t.Fatalf("не удалось создать аудио: %v", err)
	}
	got, err := CollectFiles(audioPath)
	if err != nil {
		t.Fatalf("CollectFiles вернул ошибку: %v", err)
	}
	if !reflect.DeepEqual(got, []string{audioPath}) {
		t.Fatalf("один файл: получено %#v", got)
	}

	textPath := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(textPath, []byte("тест"), 0o600); err != nil {
		t.Fatalf("не удалось создать текстовый файл: %v", err)
	}
	got, err = CollectFiles(textPath)
	if err != nil {
		t.Fatalf("CollectFiles для неподдерживаемого файла вернул ошибку: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("неподдерживаемый файл не должен попасть в результат: %#v", got)
	}
}

func TestOutputDirectory(t *testing.T) {
	root := t.TempDir()
	filePath := filepath.Join(root, "Книга.mp3")
	if err := os.WriteFile(filePath, []byte("тест"), 0o600); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}
	got, err := OutputDirectory(filePath)
	if err != nil {
		t.Fatalf("OutputDirectory для файла вернул ошибку: %v", err)
	}
	want := filepath.Join(root, OutputFolderName)
	if got != want {
		t.Fatalf("каталог для файла: получено %q, ожидается %q", got, want)
	}

	got, err = OutputDirectory(root)
	if err != nil {
		t.Fatalf("OutputDirectory для каталога вернул ошибку: %v", err)
	}
	if got != want {
		t.Fatalf("каталог для каталога: получено %q, ожидается %q", got, want)
	}
}

func TestInspectEmptyDirectoryDoesNotNeedFFmpeg(t *testing.T) {
	root := t.TempDir()
	got, err := InspectPathWithBinary(root, "")
	if err != nil {
		t.Fatalf("InspectPathWithBinary вернул ошибку: %v", err)
	}
	if got.FileCount != 0 || got.FirstFilePath != "" || got.DurationSeconds != 0 {
		t.Fatalf("пустой каталог описан неверно: %#v", got)
	}
	if got.OutputDir != filepath.Join(root, OutputFolderName) {
		t.Fatalf("каталог результатов: получено %q", got.OutputDir)
	}
}
