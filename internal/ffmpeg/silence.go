package ffmpeg

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const silenceDetectFilter = "silencedetect=noise=-35dB:d=0.6"

var silenceEventPattern = regexp.MustCompile(`(silence_start|silence_end):[ \t]*([0-9]+(?:[.,][0-9]+)?)`)

// SilenceInterval описывает одну полную паузу во входном файле.
type SilenceInterval struct {
	Start float64
	End   float64
}

// ParseSilenceIntervals разбирает пары silence_start и silence_end из вывода FFmpeg.
// Незавершённая пара в конце вывода игнорируется.
func ParseSilenceIntervals(output string) ([]SilenceInterval, error) {
	matches := silenceEventPattern.FindAllStringSubmatch(output, -1)
	var intervals []SilenceInterval
	var start float64
	haveStart := false

	for _, match := range matches {
		value, err := strconv.ParseFloat(strings.ReplaceAll(match[2], ",", "."), 64)
		if err != nil {
			return nil, fmt.Errorf("не удалось разобрать время паузы: %w", err)
		}

		switch match[1] {
		case "silence_start":
			if haveStart {
				return nil, fmt.Errorf("перед silence_end найден новый silence_start")
			}
			start = value
			haveStart = true
		case "silence_end":
			if !haveStart {
				continue
			}
			if value < start {
				return nil, fmt.Errorf("конец паузы находится раньше её начала")
			}
			intervals = append(intervals, SilenceInterval{Start: start, End: value})
			haveStart = false
		}
	}

	return intervals, nil
}

// CalculateSegmentTimes вычисляет точки разреза в шкале выходного файла.
// speed — коэффициент atempo, а паузы заданы во входной шкале времени.
func CalculateSegmentTimes(durationSec, speed float64, splitMinutes int, intervals []SilenceInterval) ([]float64, error) {
	if math.IsNaN(durationSec) || math.IsInf(durationSec, 0) || durationSec < 0 {
		return nil, fmt.Errorf("длительность входного файла должна быть неотрицательным числом")
	}
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed <= 0 {
		return nil, fmt.Errorf("скорость должна быть положительным конечным числом")
	}
	if splitMinutes < 1 {
		return nil, fmt.Errorf("длительность части должна быть не меньше одной минуты")
	}

	outDuration := durationSec / speed
	if math.IsNaN(outDuration) || math.IsInf(outDuration, 0) {
		return nil, fmt.Errorf("длительность выходного файла не может быть вычислена")
	}
	targetStep := float64(splitMinutes) * 60
	if outDuration <= targetStep {
		return nil, nil
	}

	scaledMidpoints := make([]float64, 0, len(intervals))
	for _, interval := range intervals {
		if math.IsNaN(interval.Start) || math.IsInf(interval.Start, 0) ||
			math.IsNaN(interval.End) || math.IsInf(interval.End, 0) ||
			interval.Start < 0 || interval.End < interval.Start {
			return nil, fmt.Errorf("пауза содержит недопустимые границы")
		}
		midpoint := (interval.Start + interval.End) / 2
		scaledMidpoint := midpoint / speed
		if scaledMidpoint <= 0 || scaledMidpoint >= outDuration {
			continue
		}
		scaledMidpoints = append(scaledMidpoints, scaledMidpoint)
	}
	sort.Float64s(scaledMidpoints)

	window := math.Min(90.0, targetStep*0.25)
	cursor := 0.0
	var points []float64
	for outDuration-cursor > targetStep*1.25 {
		ideal := cursor + targetStep
		bestIndex := -1
		bestDistance := math.Inf(1)
		for index, midpoint := range scaledMidpoints {
			if midpoint <= cursor || midpoint < ideal-window || midpoint > ideal+window {
				continue
			}
			distance := math.Abs(midpoint - ideal)
			if distance < bestDistance {
				bestIndex = index
				bestDistance = distance
			}
		}

		if bestIndex >= 0 {
			cursor = scaledMidpoints[bestIndex]
		} else {
			cursor = ideal
		}
		points = append(points, cursor)
	}

	// Если последний остаток короче целевого шага, удаляем последний разрез:
	// короткий хвост присоединяется к предыдущему фрагменту.
	if len(points) > 0 && outDuration-cursor < targetStep {
		points = points[:len(points)-1]
	}

	return points, nil
}

// FormatSegmentTimes оформляет точки разреза для аргумента -segment_times.
func FormatSegmentTimes(points []float64) string {
	formatted := make([]string, 0, len(points))
	for _, point := range points {
		text := strconv.FormatFloat(point, 'f', 6, 64)
		text = strings.TrimRight(text, "0")
		text = strings.TrimRight(text, ".")
		if text == "" || text == "-0" {
			text = "0"
		}
		formatted = append(formatted, text)
	}
	return strings.Join(formatted, ",")
}

// BuildSilenceDetectionArgs возвращает аргументы быстрого поиска пауз.
func BuildSilenceDetectionArgs() []string {
	return []string{"-af", silenceDetectFilter, "-f", "null", "-"}
}

// BuildSegmentArgs возвращает аргументы нарезки по заранее вычисленным точкам.
// Без точек разреза возвращается nil, чтобы кодировать один файл.
func BuildSegmentArgs(points []float64) []string {
	if len(points) == 0 {
		return nil
	}
	return []string{"-f", "segment", "-segment_times", FormatSegmentTimes(points), "-reset_timestamps", "1"}
}
