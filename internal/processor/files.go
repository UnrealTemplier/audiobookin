package processor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"audiobook-prep/internal/config"
	"audiobook-prep/internal/ffmpeg"
)

const OutputFolderName = "Перекодировано"

var supportedAudioExtensions = map[string]struct{}{
	".mp3":  {},
	".m4a":  {},
	".m4b":  {},
	".ogg":  {},
	".opus": {},
	".wav":  {},
	".flac": {},
	".wma":  {},
	".aac":  {},
	".mp4":  {},
	".mkv":  {},
}

// IsSupportedAudioFile возвращает true, если расширение файла поддерживается.
func IsSupportedAudioFile(path string) bool {
	extension := strings.ToLower(filepath.Ext(path))
	_, ok := supportedAudioExtensions[extension]
	return ok
}

// NaturalLess сравнивает имена по естественному порядку: числовые части
// сравниваются как числа, поэтому «Глава 2» предшествует «Глава 10».
func NaturalLess(a, b string) bool {
	return naturalCompare(filepath.ToSlash(a), filepath.ToSlash(b)) < 0
}

func naturalCompare(a, b string) int {
	aRunes := []rune(a)
	bRunes := []rune(b)
	aIndex, bIndex := 0, 0

	for aIndex < len(aRunes) && bIndex < len(bRunes) {
		aRune, bRune := aRunes[aIndex], bRunes[bIndex]
		if isASCIIDigit(aRune) && isASCIIDigit(bRune) {
			aEnd := aIndex
			for aEnd < len(aRunes) && isASCIIDigit(aRunes[aEnd]) {
				aEnd++
			}
			bEnd := bIndex
			for bEnd < len(bRunes) && isASCIIDigit(bRunes[bEnd]) {
				bEnd++
			}

			aNumber := strings.TrimLeft(string(aRunes[aIndex:aEnd]), "0")
			bNumber := strings.TrimLeft(string(bRunes[bIndex:bEnd]), "0")
			if aNumber == "" {
				aNumber = "0"
			}
			if bNumber == "" {
				bNumber = "0"
			}
			if len(aNumber) != len(bNumber) {
				if len(aNumber) < len(bNumber) {
					return -1
				}
				return 1
			}
			if comparison := strings.Compare(aNumber, bNumber); comparison != 0 {
				return comparison
			}

			aIndex, bIndex = aEnd, bEnd
			continue
		}

		aLower := unicode.ToLower(aRune)
		bLower := unicode.ToLower(bRune)
		if aLower < bLower {
			return -1
		}
		if aLower > bLower {
			return 1
		}
		aIndex++
		bIndex++
	}

	if aIndex < len(aRunes) {
		return 1
	}
	if bIndex < len(bRunes) {
		return -1
	}
	return strings.Compare(a, b)
}

func isASCIIDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

// CollectFiles рекурсивно собирает поддерживаемые аудиофайлы.
// Каталоги с именем «Перекодировано» пропускаются, чтобы повторный запуск
// не обрабатывал уже созданные результаты.
func CollectFiles(inputPath string) ([]string, error) {
	if strings.TrimSpace(inputPath) == "" {
		return nil, fmt.Errorf("путь к входному файлу или каталогу не задан")
	}

	absolutePath, err := filepath.Abs(inputPath)
	if err != nil {
		return nil, fmt.Errorf("не удалось определить абсолютный путь: %w", err)
	}
	info, err := os.Stat(absolutePath)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать входной путь: %w", err)
	}

	if !info.IsDir() {
		if info.Mode().IsRegular() && IsSupportedAudioFile(absolutePath) {
			return []string{absolutePath}, nil
		}
		return nil, nil
	}

	var files []string
	err = filepath.WalkDir(absolutePath, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if strings.EqualFold(entry.Name(), OutputFolderName) {
				return filepath.SkipDir
			}
			return nil
		}

		entryInfo, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		if entryInfo.Mode().IsRegular() && IsSupportedAudioFile(path) {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("не удалось обойти каталог: %w", err)
	}

	sort.Slice(files, func(i, j int) bool {
		return NaturalLess(files[i], files[j])
	})
	return files, nil
}

// OutputDirectory возвращает каталог результатов для выбранного файла или каталога.
func OutputDirectory(inputPath string) (string, error) {
	if strings.TrimSpace(inputPath) == "" {
		return "", fmt.Errorf("путь к входному файлу или каталогу не задан")
	}
	absolutePath, err := filepath.Abs(inputPath)
	if err != nil {
		return "", fmt.Errorf("не удалось определить абсолютный путь: %w", err)
	}
	info, err := os.Stat(absolutePath)
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать входной путь: %w", err)
	}
	if info.IsDir() {
		return filepath.Join(absolutePath, OutputFolderName), nil
	}
	return filepath.Join(filepath.Dir(absolutePath), OutputFolderName), nil
}

// InspectPath описывает выбранный путь и длительность первого аудиофайла.
// Для получения длительности используется встроенный FFmpeg.
func InspectPath(inputPath string) (config.InputInfo, error) {
	return inspectPath(inputPath, "")
}

// InspectPathWithBinary описывает выбранный путь с указанным бинарником FFmpeg.
// Он полезен для тестов и для вызова с уже распакованным бинарником.
func InspectPathWithBinary(inputPath, binaryPath string) (config.InputInfo, error) {
	return inspectPath(inputPath, binaryPath)
}

func inspectPath(inputPath, binaryPath string) (config.InputInfo, error) {
	files, err := CollectFiles(inputPath)
	if err != nil {
		return config.InputInfo{}, err
	}
	absolutePath, err := filepath.Abs(inputPath)
	if err != nil {
		return config.InputInfo{}, fmt.Errorf("не удалось определить абсолютный путь: %w", err)
	}
	info, err := os.Stat(absolutePath)
	if err != nil {
		return config.InputInfo{}, fmt.Errorf("не удалось прочитать входной путь: %w", err)
	}
	outputDir, err := OutputDirectory(absolutePath)
	if err != nil {
		return config.InputInfo{}, err
	}

	result := config.InputInfo{
		InputPath: absolutePath,
		IsDir:     info.IsDir(),
		FileCount: len(files),
		OutputDir: outputDir,
	}
	if len(files) == 0 {
		return result, nil
	}
	result.FirstFilePath = files[0]
	result.FirstFileName = filepath.Base(files[0])

	if strings.TrimSpace(binaryPath) == "" {
		binaryPath, err = ffmpeg.EnsureBinary()
		if err != nil {
			return config.InputInfo{}, fmt.Errorf("не удалось подготовить FFmpeg: %w", err)
		}
	}
	duration, err := ffmpeg.GetDuration(context.Background(), binaryPath, files[0])
	if err != nil {
		return config.InputInfo{}, fmt.Errorf("не удалось прочитать длительность первого файла: %w", err)
	}
	result.DurationSeconds = duration
	return result, nil
}
