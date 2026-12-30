package metadata

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.senan.xyz/taglib"
)

// Один MPEG-кадр представляет собой небольшой валидный MP3 без отдельного
// двоичного файла в репозитории.
const testMP3Base64 = "/+NIxAAAAANIAAAAAExBTUUzLjEwMFVVVVVVVVVVVVVVTEFNRTMuMTAwVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVV"

func TestOutputFileNameWithNumberPrefix(t *testing.T) {
	tests := []struct {
		total int
		index int
		want  string
	}{
		{total: 5, index: 1, want: "001_Книга.mp3"},
		{total: 5, index: 5, want: "005_Книга.mp3"},
		{total: 100, index: 1, want: "001_Книга.mp3"},
		{total: 100, index: 100, want: "100_Книга.mp3"},
		{total: 1050, index: 1, want: "0001_Книга.mp3"},
		{total: 1050, index: 1050, want: "1050_Книга.mp3"},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("%d_%d", test.total, test.index), func(t *testing.T) {
			got, err := OutputFileName("Книга.wav", test.index, test.total, true, false)
			if err != nil {
				t.Fatalf("не удалось сформировать имя: %v", err)
			}
			if got != test.want {
				t.Fatalf("имя файла: получено %q, ожидается %q", got, test.want)
			}
		})
	}
}

func TestOutputFileNameWithoutNumberPrefix(t *testing.T) {
	got, err := OutputFileName("Книга.wav", 1, 1, false, false)
	if err != nil {
		t.Fatalf("не удалось сформировать имя без нумерации: %v", err)
	}
	if got != "Книга.mp3" {
		t.Fatalf("имя без нумерации: получено %q", got)
	}

	got, err = OutputFileName("Книга.mp3", 2, 3, false, true)
	if err != nil {
		t.Fatalf("не удалось сформировать имя части: %v", err)
	}
	if got != "Книга_2.mp3" {
		t.Fatalf("имя части: получено %q", got)
	}
}

func TestOutputFileNameRejectsInvalidIndex(t *testing.T) {
	if _, err := OutputFileName("Книга.wav", 0, 5, true, false); err == nil {
		t.Fatal("ожидалась ошибка для номера, меньшего единицы")
	}
	if _, err := OutputFileName("Книга.wav", 6, 5, true, false); err == nil {
		t.Fatal("ожидалась ошибка для номера больше общего числа файлов")
	}
}

func TestWriteTrackNumbers(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(testMP3Base64)
	if err != nil {
		t.Fatalf("не удалось декодировать тестовый MP3: %v", err)
	}

	dir := t.TempDir()
	paths := make([]string, 2)
	for i := range paths {
		paths[i] = filepath.Join(dir, fmt.Sprintf("%d.mp3", i+1))
		if err := os.WriteFile(paths[i], data, 0o600); err != nil {
			t.Fatalf("не удалось создать тестовый MP3: %v", err)
		}
		tags := map[string][]string{
			taglib.Title:       {"Тестовая книга"},
			taglib.TrackNumber: {"99"},
		}
		if err := taglib.WriteTags(paths[i], tags, 0); err != nil {
			t.Fatalf("не удалось подготовить тестовые теги: %v", err)
		}
	}

	if err := WriteTrackNumbers(paths); err != nil {
		t.Fatalf("не удалось записать номера треков: %v", err)
	}

	for i, path := range paths {
		tags, err := taglib.ReadTags(path)
		if err != nil {
			t.Fatalf("не удалось прочитать теги файла %q: %v", path, err)
		}
		wantTrack := fmt.Sprintf("%d/2", i+1)
		if !slices.Equal(tags[taglib.TrackNumber], []string{wantTrack}) {
			t.Fatalf("TRACKNUMBER файла %q: получено %q, ожидается %q", path, tags[taglib.TrackNumber], wantTrack)
		}
		if !slices.Equal(tags[taglib.Title], []string{"Тестовая книга"}) {
			t.Fatalf("существующий тег названия был потерян в файле %q", path)
		}
	}
}
