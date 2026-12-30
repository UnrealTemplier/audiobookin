package ffmpeg

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

// EnsureBinary распаковывает встроенный FFmpeg в каталог кэша пользователя.
func EnsureBinary() (string, error) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("не удалось определить каталог кэша: %w", err)
	}

	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	return ensureBinary(embeddedFFmpeg, cacheDir, suffix)
}

func ensureBinary(data []byte, cacheDir, suffix string) (string, error) {
	if len(data) == 0 {
		return "", fmt.Errorf("встроенный бинарник FFmpeg пуст")
	}

	digest := sha256.Sum256(data)
	hash := hex.EncodeToString(digest[:])[:12]
	dir := filepath.Join(cacheDir, "AudioBookPrep", "bin")
	path := filepath.Join(dir, "ffmpeg_"+hash+suffix)

	if info, err := os.Stat(path); err == nil {
		if info.Mode().IsRegular() && info.Size() > 0 {
			return path, nil
		}
	} else if !os.IsNotExist(err) {
		return "", fmt.Errorf("не удалось проверить файл кэша: %w", err)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("не удалось создать каталог кэша: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".ffmpeg-*")
	if err != nil {
		return "", fmt.Errorf("не удалось создать временный файл: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("не удалось открыть встроенный архив: %w", err)
	}
	_, copyErr := io.Copy(tmp, reader)
	closeErr := reader.Close()
	if copyErr != nil {
		return "", fmt.Errorf("не удалось распаковать FFmpeg: %w", copyErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("не удалось завершить распаковку FFmpeg: %w", closeErr)
	}
	if err := tmp.Sync(); err != nil {
		return "", fmt.Errorf("не удалось сохранить распакованный FFmpeg: %w", err)
	}
	if err := tmp.Chmod(0o755); err != nil {
		return "", fmt.Errorf("не удалось установить права на FFmpeg: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("не удалось закрыть распакованный FFmpeg: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		if info, statErr := os.Stat(path); statErr == nil && info.Size() == 0 {
			if removeErr := os.Remove(path); removeErr != nil {
				return "", fmt.Errorf("не удалось заменить пустой файл кэша: %w", removeErr)
			}
			if renameErr := os.Rename(tmpPath, path); renameErr != nil {
				return "", fmt.Errorf("не удалось поместить FFmpeg в каталог кэша: %w", renameErr)
			}
			return path, nil
		}
		return "", fmt.Errorf("не удалось поместить FFmpeg в каталог кэша: %w", err)
	}

	return path, nil
}
