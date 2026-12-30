package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"
)

const (
	helperProcessEnv = "AUDIOBOOKPREP_TEST_HELPER"
	helperModeEnv    = "AUDIOBOOKPREP_TEST_MODE"
)

// TestHelperProcess используется как заменитель FFmpeg в тестах запуска процессов.
func TestHelperProcess(t *testing.T) {
	if os.Getenv(helperProcessEnv) != "1" {
		return
	}

	switch os.Getenv(helperModeEnv) {
	case "progress":
		fmt.Fprint(os.Stdout, "out_time_us=1000")
		fmt.Fprint(os.Stdout, "000\n")
		fmt.Fprintln(os.Stdout, "out_time_ms=9999999")
		fmt.Fprintln(os.Stdout, "out_time_us=2500000")
		fmt.Fprintln(os.Stdout, "progress=end")
		os.Exit(0)
	case "cancel":
		fmt.Fprintln(os.Stdout, "out_time_us=0")
		time.Sleep(30 * time.Second)
		os.Exit(0)
	default:
		os.Exit(2)
	}
}

func helperArgs() []string {
	return []string{"-test.run=^TestHelperProcess$"}
}

func TestParseDuration(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   float64
	}{
		{
			name:   "стандартный вывод",
			output: "Input #0, wav, from 'input.wav':\n  Duration: 00:01:02.500000, start: 0.000000, bitrate: 1411 kb/s\n",
			want:   62.5,
		},
		{
			name:   "большая длительность и запятая",
			output: "Duration: 1:02:03,456, start: 0.000000",
			want:   3723.456,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ParseDuration(test.output)
			if err != nil {
				t.Fatalf("ParseDuration вернул ошибку: %v", err)
			}
			if got != test.want {
				t.Fatalf("длительность: получено %v, ожидается %v", got, test.want)
			}
		})
	}

	for _, output := range []string{"", "Duration: N/A", "Duration: 00:99:10.0", "Duration: 00:00:60.0"} {
		if _, err := ParseDuration(output); err == nil {
			t.Errorf("ParseDuration(%q) должен вернуть ошибку", output)
		}
	}
}

func TestParseProgressLine(t *testing.T) {
	value, ok := ParseProgressLine("out_time_us=123456\r")
	if !ok || value != 123456 {
		t.Fatalf("out_time_us: получено (%d, %v)", value, ok)
	}
	for _, line := range []string{"out_time_ms=123456", "out_time=00:00:01.000000", "out_time_us=abc", "out_time_us=-1", "progress=end"} {
		if _, ok := ParseProgressLine(line); ok {
			t.Errorf("строка %q не должна разбираться как out_time_us", line)
		}
	}
}

func TestRunStreamsProgress(t *testing.T) {
	t.Setenv(helperProcessEnv, "1")
	t.Setenv(helperModeEnv, "progress")

	var got []int64
	err := Run(context.Background(), os.Args[0], helperArgs(), func(value int64) {
		got = append(got, value)
	})
	if err != nil {
		t.Fatalf("Run вернул ошибку: %v", err)
	}
	want := []int64{1000000, 2500000}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("прогресс: получено %v, ожидается %v", got, want)
	}
}

func TestRunCancellation(t *testing.T) {
	t.Setenv(helperProcessEnv, "1")
	t.Setenv(helperModeEnv, "cancel")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(100*time.Millisecond, cancel)
	defer timer.Stop()

	started := time.Now()
	err := Run(ctx, os.Args[0], helperArgs(), nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ожидалась отмена контекста, получена ошибка: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("процесс не был завершён вовремя: %v", elapsed)
	}
}

func TestGetDuration(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("тест использует скрипт командной оболочки")
	}

	binary := filepath.Join(t.TempDir(), "ffmpeg")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' 'Input #0, wav, from input.wav:' '  Duration: 00:01:02.500000, start: 0.000000' >&2\n" +
		"exit 1\n"
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatalf("не удалось создать тестовый FFmpeg: %v", err)
	}

	got, err := GetDuration(context.Background(), binary, "input.wav")
	if err != nil {
		t.Fatalf("GetDuration вернул ошибку: %v", err)
	}
	if got != 62.5 {
		t.Fatalf("длительность: получено %v, ожидается 62.5", got)
	}
}

func TestFFmpegVersion(t *testing.T) {
	binary, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg не установлен в системе")
	}
	if err := Run(context.Background(), binary, []string{"-version"}, nil); err != nil {
		t.Fatalf("ffmpeg -version вернул ошибку: %v", err)
	}
}
