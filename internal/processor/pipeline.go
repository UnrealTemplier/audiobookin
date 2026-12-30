package processor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"audiobook-prep/internal/config"
	"audiobook-prep/internal/ffmpeg"
	"audiobook-prep/internal/metadata"
)

// Pipeline обрабатывает выбранный файл или каталог и передаёт события прогресса.
// BinaryPath можно оставить пустым, тогда будет использован встроенный FFmpeg.
type Pipeline struct {
	BinaryPath string
	OnProgress func(config.ProgressEvent)
}

// Run создаёт конвейер с встроенным FFmpeg и необязательным обработчиком событий.
func Run(ctx context.Context, opts config.ProcessOptions, onProgress func(config.ProgressEvent)) error {
	pipeline := Pipeline{OnProgress: onProgress}
	return pipeline.Run(ctx, opts)
}

type stagedOutput struct {
	path       string
	inputName  string
	split      bool
	localIndex int
}

// Run выполняет обработку до полного завершения или отмены контекста.
// Все промежуточные файлы находятся во временном каталоге и удаляются при ошибке.
func (p *Pipeline) Run(ctx context.Context, opts config.ProcessOptions) (retErr error) {
	event := config.ProgressEvent{}
	var workDir string
	var published []string
	completed := false

	defer func() {
		if workDir != "" {
			if err := os.RemoveAll(workDir); err != nil {
				retErr = errors.Join(retErr, fmt.Errorf("не удалось очистить временные файлы: %w", err))
			}
		}
		if !completed {
			for _, path := range published {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					retErr = errors.Join(retErr, fmt.Errorf("не удалось удалить незавершённый результат %q: %w", path, err))
				}
			}
		}
		if retErr != nil {
			event.Stage = "Ошибка"
			event.Done = false
			event.Error = processingErrorText(retErr)
			p.emit(event)
		}
	}()

	if ctx == nil {
		return fmt.Errorf("контекст обработки не задан")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := opts.Settings.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(opts.InputPath) == "" {
		return fmt.Errorf("путь к входному файлу или каталогу не задан")
	}

	absoluteInput, err := filepath.Abs(opts.InputPath)
	if err != nil {
		return fmt.Errorf("не удалось определить абсолютный путь: %w", err)
	}
	files, err := CollectFiles(absoluteInput)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		info, statErr := os.Stat(absoluteInput)
		if statErr != nil {
			return fmt.Errorf("не удалось прочитать входной путь: %w", statErr)
		}
		if info.IsDir() {
			return fmt.Errorf("в выбранной папке не найдено поддерживаемых аудиофайлов")
		}
		return fmt.Errorf("выбранный файл имеет неподдерживаемый формат")
	}

	outputDir, err := OutputDirectory(absoluteInput)
	if err != nil {
		return err
	}
	event.OutputDir = outputDir
	event.TotalFiles = len(files)
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("не удалось создать каталог результатов: %w", err)
	}

	binaryPath := p.BinaryPath
	if strings.TrimSpace(binaryPath) == "" {
		binaryPath, err = ffmpeg.EnsureBinary()
		if err != nil {
			return fmt.Errorf("не удалось подготовить FFmpeg: %w", err)
		}
	}
	workDir, err = os.MkdirTemp(outputDir, ".processing-")
	if err != nil {
		return fmt.Errorf("не удалось создать временный каталог: %w", err)
	}

	event.Stage = "Подготавливаю обработку…"
	p.emit(event)

	var staged []stagedOutput
	totalInputs := len(files)
	for fileIndex, inputPath := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		event.CurrentFile = fileIndex + 1
		event.Percent = float64(fileIndex) / float64(totalInputs) * 100
		event.Stage = fmt.Sprintf("Обрабатываю файл %d из %d…", fileIndex+1, totalInputs)

		inputDir := filepath.Join(workDir, fmt.Sprintf("%04d", fileIndex+1))
		if err := os.Mkdir(inputDir, 0o755); err != nil {
			return fmt.Errorf("не удалось создать временный каталог для файла: %w", err)
		}

		duration, err := ffmpeg.GetDuration(ctx, binaryPath, inputPath)
		if err != nil {
			return fmt.Errorf("не удалось прочитать длительность файла %q: %w", inputPath, err)
		}
		speed := 1.0
		if opts.SpeedEnabled {
			speed = opts.Speed
		}
		outDuration := duration / speed
		shouldDetectSilence := opts.SplitEnabled && outDuration > float64(opts.SplitMinutes*60)
		var points []float64
		if shouldDetectSilence {
			event.Stage = "Ищу паузы для нарезки…"
			p.emit(event)
			points, err = findSegmentPoints(ctx, binaryPath, inputPath, duration, speed, opts.SplitMinutes)
			if err != nil {
				return err
			}
		}

		event.Stage = fmt.Sprintf("Обрабатываю файл %d из %d…", fileIndex+1, totalInputs)
		p.emit(event)
		onProgress := func(value int64) {
			fraction := float64(value) / (outDuration * 1e6)
			if fraction < 0 {
				fraction = 0
			}
			if fraction > 1 {
				fraction = 1
			}
			event.Percent = (float64(fileIndex) + fraction) / float64(totalInputs) * 100
			p.emit(event)
		}
		outputPaths, err := encodeOutput(ctx, binaryPath, inputPath, inputDir, opts.Settings, points, onProgress)
		if err != nil {
			return err
		}
		for segmentIndex, path := range outputPaths {
			staged = append(staged, stagedOutput{
				path:       path,
				inputName:  filepath.Base(inputPath),
				split:      len(outputPaths) > 1,
				localIndex: segmentIndex + 1,
			})
		}
		event.Percent = float64(fileIndex+1) / float64(totalInputs) * 100
		p.emit(event)
	}

	if len(staged) == 0 {
		return fmt.Errorf("обработка не создала выходные аудиофайлы")
	}
	totalOutputs := len(staged)
	finalNames := make([]string, len(staged))
	seenNames := make(map[string]struct{}, len(staged))
	for index, item := range staged {
		nameIndex := index + 1
		if !opts.NumberPrefix {
			nameIndex = item.localIndex
		}
		name, err := metadata.OutputFileName(item.inputName, nameIndex, totalOutputs, opts.NumberPrefix, item.split)
		if err != nil {
			return fmt.Errorf("не удалось сформировать имя выходного файла: %w", err)
		}
		finalPath := filepath.Join(outputDir, name)
		key := finalPath
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if _, exists := seenNames[key]; exists {
			return fmt.Errorf("несколько выходных файлов имеют одинаковое имя %q", name)
		}
		seenNames[key] = struct{}{}
		finalNames[index] = name
	}

	event.Stage = "Записываю номера треков…"
	p.emit(event)
	if err := ctx.Err(); err != nil {
		return err
	}
	stagedPaths := make([]string, len(staged))
	for index, item := range staged {
		stagedPaths[index] = item.path
	}
	if err := metadata.WriteTrackNumbers(stagedPaths); err != nil {
		return err
	}

	for index, item := range staged {
		if err := ctx.Err(); err != nil {
			return err
		}
		destination := filepath.Join(outputDir, finalNames[index])
		if err := replaceFile(item.path, destination); err != nil {
			return fmt.Errorf("не удалось сохранить результат %q: %w", destination, err)
		}
		published = append(published, destination)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.RemoveAll(workDir); err != nil {
		return fmt.Errorf("не удалось очистить временные файлы: %w", err)
	}
	workDir = ""
	completed = true

	event.Stage = "Готово"
	event.Percent = 100
	event.CurrentFile = totalInputs
	event.TotalFiles = totalInputs
	event.Done = true
	event.Error = ""
	event.OutputDir = outputDir
	p.emit(event)
	return nil
}

func (p *Pipeline) emit(event config.ProgressEvent) {
	if p.OnProgress != nil {
		p.OnProgress(event)
	}
}

func processingErrorText(err error) string {
	if errors.Is(err, context.Canceled) {
		return "Обработка отменена"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "Превышено время обработки"
	}
	return err.Error()
}

func findSegmentPoints(ctx context.Context, binaryPath, inputPath string, duration, speed float64, splitMinutes int) ([]float64, error) {
	args := append([]string{"-i", inputPath}, ffmpeg.BuildSilenceDetectionArgs()...)
	stderr, err := ffmpeg.RunWithStderr(ctx, binaryPath, args, nil)
	if err != nil {
		return nil, fmt.Errorf("не удалось найти паузы для нарезки: %w", err)
	}
	intervals, err := ffmpeg.ParseSilenceIntervals(stderr)
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать паузы для нарезки: %w", err)
	}
	points, err := ffmpeg.CalculateSegmentTimes(duration, speed, splitMinutes, intervals)
	if err != nil {
		return nil, fmt.Errorf("не удалось вычислить точки нарезки: %w", err)
	}
	return points, nil
}

func encodeOutput(ctx context.Context, binaryPath, inputPath, inputDir string, settings config.Settings, points []float64, onProgress func(int64)) ([]string, error) {
	args := []string{"-y", "-i", inputPath, "-map", "0:a:0"}
	args = append(args, ffmpeg.BuildFilterArgs(settings)...)
	args = append(args, ffmpeg.BuildEncodingArgs(settings)...)
	args = append(args, "-progress", "pipe:1", "-nostats")

	outputPath := filepath.Join(inputDir, "part_001.mp3")
	if len(points) > 0 {
		outputPath = filepath.Join(inputDir, "part_%03d.mp3")
		args = append(args, ffmpeg.BuildSegmentArgs(points)...)
		args = append(args, "-segment_format", "mp3")
	}
	args = append(args, outputPath)
	if err := ffmpeg.Run(ctx, binaryPath, args, onProgress); err != nil {
		return nil, fmt.Errorf("не удалось закодировать файл %q: %w", inputPath, err)
	}

	if len(points) == 0 {
		if err := checkOutputFile(outputPath); err != nil {
			return nil, err
		}
		return []string{outputPath}, nil
	}

	matches, err := filepath.Glob(filepath.Join(inputDir, "part_*.mp3"))
	if err != nil {
		return nil, fmt.Errorf("не удалось найти временные части: %w", err)
	}
	sort.Slice(matches, func(i, j int) bool {
		return NaturalLess(filepath.Base(matches[i]), filepath.Base(matches[j]))
	})
	if len(matches) == 0 {
		return nil, fmt.Errorf("FFmpeg не создал ни одной части файла %q", inputPath)
	}
	for _, path := range matches {
		if err := checkOutputFile(path); err != nil {
			return nil, err
		}
	}
	return matches, nil
}

func checkOutputFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("не удалось прочитать созданный файл %q: %w", path, err)
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("созданный файл %q пуст или имеет неверный тип", path)
	}
	return nil
}

func replaceFile(source, destination string) error {
	if _, err := os.Lstat(destination); err == nil {
		if err := os.Remove(destination); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(source, destination)
}
