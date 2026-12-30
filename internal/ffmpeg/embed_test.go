package ffmpeg

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestEnsureBinaryExtractsAndPreservesExisting(t *testing.T) {
	original := []byte("синтетический бинарник FFmpeg")
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write(original); err != nil {
		t.Fatalf("не удалось сжать тестовые данные: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("не удалось завершить сжатие тестовых данных: %v", err)
	}

	cacheDir := t.TempDir()
	path, err := ensureBinary(compressed.Bytes(), cacheDir, "")
	if err != nil {
		t.Fatalf("не удалось распаковать тестовый бинарник: %v", err)
	}

	digest := sha256.Sum256(compressed.Bytes())
	wantName := "ffmpeg_" + hex.EncodeToString(digest[:])[:12]
	if filepath.Base(path) != wantName {
		t.Fatalf("имя файла кэша: получено %q, ожидается %q", filepath.Base(path), wantName)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("не удалось прочитать распакованный файл: %v", err)
	}
	if !bytes.Equal(content, original) {
		t.Fatal("распакованные данные не совпадают с исходными")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("не удалось проверить права файла: %v", err)
		}
		if info.Mode().Perm() != 0o755 {
			t.Fatalf("права файла: получено %o, ожидается 755", info.Mode().Perm())
		}
	}

	existing := []byte("уже существующий файл")
	if err := os.WriteFile(path, existing, 0o755); err != nil {
		t.Fatalf("не удалось изменить файл кэша: %v", err)
	}
	secondPath, err := ensureBinary(compressed.Bytes(), cacheDir, "")
	if err != nil {
		t.Fatalf("повторный вызов вернул ошибку: %v", err)
	}
	if secondPath != path {
		t.Fatalf("повторный вызов вернул другой путь: %q вместо %q", secondPath, path)
	}
	content, err = os.ReadFile(path)
	if err != nil {
		t.Fatalf("не удалось проверить файл после повторного вызова: %v", err)
	}
	if !bytes.Equal(content, existing) {
		t.Fatal("повторный вызов перезаписал существующий файл")
	}
}

func TestEnsureBinaryRejectsInvalidArchive(t *testing.T) {
	if _, err := ensureBinary([]byte("не архив"), t.TempDir(), ""); err == nil {
		t.Fatal("ожидалась ошибка для повреждённого архива")
	}
}
