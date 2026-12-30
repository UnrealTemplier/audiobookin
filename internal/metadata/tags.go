package metadata

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"go.senan.xyz/taglib"
)

// OutputFileName строит итоговое имя MP3-файла.
// index нумеруется с единицы, total — общее число выходных файлов.
// splitFile означает, что один исходный файл был нарезан на несколько частей.
func OutputFileName(inputName string, index, total int, numberPrefix, splitFile bool) (string, error) {
	if strings.TrimSpace(inputName) == "" {
		return "", fmt.Errorf("имя исходного файла не задано")
	}
	if total <= 0 {
		return "", fmt.Errorf("общее число выходных файлов должно быть положительным")
	}
	if index < 1 || index > total {
		return "", fmt.Errorf("номер файла %d находится вне диапазона от 1 до %d", index, total)
	}

	name := filepath.Base(inputName)
	extension := filepath.Ext(name)
	base := strings.TrimSuffix(name, extension)
	if base == "" {
		return "", fmt.Errorf("в имени исходного файла не найдена основная часть")
	}

	if numberPrefix {
		width := max(len(strconv.Itoa(total)), 3)
		return fmt.Sprintf("%0*d_%s.mp3", width, index, base), nil
	}

	if splitFile {
		return fmt.Sprintf("%s_%d.mp3", base, index), nil
	}
	return base + ".mp3", nil
}

// WriteTrackNumbers записывает TRACKNUMBER в формате «номер/общее число»
// для каждого выходного MP3. Существующие теги при этом сохраняются.
func WriteTrackNumbers(paths []string) error {
	if len(paths) == 0 {
		return fmt.Errorf("нет выходных MP3-файлов для записи номеров")
	}

	total := len(paths)
	for i, path := range paths {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("путь к выходному MP3-файлу №%d не задан", i+1)
		}

		trackNumber := fmt.Sprintf("%d/%d", i+1, total)
		tags := map[string][]string{
			taglib.TrackNumber: {trackNumber},
		}
		if err := taglib.WriteTags(path, tags, 0); err != nil {
			return fmt.Errorf("не удалось записать номер трека в файле %q: %w", path, err)
		}
	}
	return nil
}
