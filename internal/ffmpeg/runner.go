package ffmpeg

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var durationPattern = regexp.MustCompile(`Duration:[ \t]*([0-9]+):([0-9]{1,2}):([0-9]{1,2}(?:[.,][0-9]+)?)`)

// ParseDuration извлекает длительность из вывода команды ffmpeg -i.
func ParseDuration(output string) (float64, error) {
	matches := durationPattern.FindStringSubmatch(output)
	if matches == nil {
		return 0, fmt.Errorf("в выводе FFmpeg не найдена длительность")
	}

	hours, err := strconv.Atoi(matches[1])
	if err != nil {
		return 0, fmt.Errorf("не удалось разобрать часы длительности: %w", err)
	}
	minutes, err := strconv.Atoi(matches[2])
	if err != nil {
		return 0, fmt.Errorf("не удалось разобрать минуты длительности: %w", err)
	}
	secondsText := strings.ReplaceAll(matches[3], ",", ".")
	seconds, err := strconv.ParseFloat(secondsText, 64)
	if err != nil {
		return 0, fmt.Errorf("не удалось разобрать секунды длительности: %w", err)
	}
	if minutes > 59 || seconds < 0 || seconds >= 60 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return 0, fmt.Errorf("в выводе FFmpeg указана недопустимая длительность")
	}

	duration := float64(hours)*3600 + float64(minutes)*60 + seconds
	if duration < 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return 0, fmt.Errorf("в выводе FFmpeg указана недопустимая длительность")
	}
	return duration, nil
}

// ParseProgressLine разбирает строку out_time_us из потока -progress pipe:1.
func ParseProgressLine(line string) (int64, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "out_time_us=") {
		return 0, false
	}
	valueText := strings.TrimSpace(strings.TrimPrefix(line, "out_time_us="))
	value, err := strconv.ParseInt(valueText, 10, 64)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

// progressWriter разбирает строки прогресса по мере их поступления.
type progressWriter struct {
	pending    []byte
	onProgress func(int64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	written := len(p)
	w.pending = append(w.pending, p...)
	for {
		newline := bytes.IndexByte(w.pending, '\n')
		if newline < 0 {
			break
		}
		w.handleLine(string(w.pending[:newline]))
		copy(w.pending, w.pending[newline+1:])
		w.pending = w.pending[:len(w.pending)-newline-1]
	}
	return written, nil
}

func (w *progressWriter) handleLine(line string) {
	if w.onProgress == nil {
		return
	}
	if value, ok := ParseProgressLine(line); ok {
		w.onProgress(value)
	}
}

func (w *progressWriter) flush() {
	if len(w.pending) == 0 {
		return
	}
	w.handleLine(string(w.pending))
	w.pending = nil
}

// RunWithStderr запускает FFmpeg и возвращает его стандартный поток ошибок.
// Колбэк получает значение out_time_us для каждой строки прогресса.
func RunWithStderr(ctx context.Context, binaryPath string, args []string, onProgress func(int64)) (string, error) {
	if ctx == nil {
		return "", fmt.Errorf("контекст не может быть пустым")
	}
	if strings.TrimSpace(binaryPath) == "" {
		return "", fmt.Errorf("путь к FFmpeg не задан")
	}

	cmd := exec.CommandContext(ctx, binaryPath, args...)
	configureProcess(cmd)
	cmd.Cancel = func() error {
		return killProcess(cmd)
	}

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	progress := &progressWriter{onProgress: onProgress}
	cmd.Stdout = progress

	if err := cmd.Start(); err != nil {
		return stderr.String(), fmt.Errorf("не удалось запустить FFmpeg: %w", err)
	}
	waitErr := cmd.Wait()
	progress.flush()

	if ctxErr := ctx.Err(); ctxErr != nil {
		return stderr.String(), ctxErr
	}
	if waitErr != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return stderr.String(), fmt.Errorf("FFmpeg завершился с ошибкой: %w: %s", waitErr, detail)
		}
		return stderr.String(), fmt.Errorf("FFmpeg завершился с ошибкой: %w", waitErr)
	}
	return stderr.String(), nil
}

// Run запускает FFmpeg и при необходимости получает события прогресса.
func Run(ctx context.Context, binaryPath string, args []string, onProgress func(int64)) error {
	_, err := RunWithStderr(ctx, binaryPath, args, onProgress)
	return err
}

// GetDuration извлекает длительность входного файла через ffmpeg -i без ffprobe.
func GetDuration(ctx context.Context, binaryPath, inputPath string) (float64, error) {
	if strings.TrimSpace(inputPath) == "" {
		return 0, fmt.Errorf("путь к входному файлу не задан")
	}

	stderr, runErr := RunWithStderr(ctx, binaryPath, []string{"-i", inputPath}, nil)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return 0, ctxErr
	}
	duration, parseErr := ParseDuration(stderr)
	if parseErr == nil {
		if duration <= 0 {
			return 0, fmt.Errorf("длительность входного файла должна быть положительной")
		}
		return duration, nil
	}
	if runErr != nil {
		detail := strings.TrimSpace(stderr)
		if detail != "" {
			return 0, fmt.Errorf("не удалось прочитать длительность: %w: %s", runErr, detail)
		}
		return 0, fmt.Errorf("не удалось прочитать длительность: %w", runErr)
	}
	return 0, parseErr
}
