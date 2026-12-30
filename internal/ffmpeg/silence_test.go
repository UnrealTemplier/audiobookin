package ffmpeg

import (
	"reflect"
	"testing"
)

func TestParseSilenceIntervals(t *testing.T) {
	output := `
[silencedetect @ 0x1] silence_start: 12.5
[silencedetect @ 0x1] silence_end: 14.25 | silence_duration: 1.75
[silencedetect @ 0x1] silence_start: 30
[silencedetect @ 0x1] silence_end: 32,5 | silence_duration: 2,5
`
	want := []SilenceInterval{{Start: 12.5, End: 14.25}, {Start: 30, End: 32.5}}
	got, err := ParseSilenceIntervals(output)
	if err != nil {
		t.Fatalf("ParseSilenceIntervals вернул ошибку: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("паузы: получено %#v, ожидается %#v", got, want)
	}
}

func TestParseSilenceIntervalsIgnoresIncompletePairs(t *testing.T) {
	got, err := ParseSilenceIntervals("silence_end: 4\nsilence_start: 8\n")
	if err != nil {
		t.Fatalf("ParseSilenceIntervals вернул ошибку: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("ожидалось отсутствие полных пауз, получено %#v", got)
	}

	for _, output := range []string{
		"silence_start: 5\nsilence_start: 6",
		"silence_start: 5\nsilence_end: 4",
	} {
		if _, err := ParseSilenceIntervals(output); err == nil {
			t.Errorf("вывод %q должен вернуть ошибку", output)
		}
	}
}

func TestBuildSilenceDetectionArgs(t *testing.T) {
	want := []string{"-af", "silencedetect=noise=-35dB:d=0.6", "-f", "null", "-"}
	if got := BuildSilenceDetectionArgs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("аргументы поиска пауз: получено %v, ожидается %v", got, want)
	}
}

func checkSegmentTimes(t *testing.T, duration, speed float64, minutes int, intervals []SilenceInterval, want []float64) {
	t.Helper()
	got, err := CalculateSegmentTimes(duration, speed, minutes, intervals)
	if err != nil {
		t.Fatalf("CalculateSegmentTimes вернул ошибку: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("точки разреза: получено %v, ожидается %v", got, want)
	}
}

func TestCalculateSegmentTimes(t *testing.T) {
	t.Run("ближайшая пауза в окне", func(t *testing.T) {
		intervals := []SilenceInterval{
			{Start: 585, End: 595},
			{Start: 615, End: 625},
			{Start: 1185, End: 1195},
		}
		checkSegmentTimes(t, 1800, 1, 10, intervals, []float64{590, 1190})
	})

	t.Run("фоллбэк без пауз", func(t *testing.T) {
		checkSegmentTimes(t, 3600, 1, 20, nil, []float64{1200, 2400})
	})

	t.Run("скорость 1,25", func(t *testing.T) {
		intervals := []SilenceInterval{
			{Start: 1490, End: 1510},
			{Start: 2990, End: 3010},
		}
		checkSegmentTimes(t, 4500, 1.25, 20, intervals, []float64{1200, 2400})
	})

	t.Run("скорость 0,85", func(t *testing.T) {
		intervals := []SilenceInterval{
			{Start: 1010, End: 1030},
			{Start: 2030, End: 2050},
		}
		checkSegmentTimes(t, 3060, 0.85, 20, intervals, []float64{1200, 2400})
	})

	t.Run("короткий файл", func(t *testing.T) {
		checkSegmentTimes(t, 600, 1, 10, nil, nil)
	})

	t.Run("короткий хвост присоединяется к предыдущему фрагменту", func(t *testing.T) {
		checkSegmentTimes(t, 3000, 1, 20, nil, []float64{1200})
	})
}

func TestCalculateSegmentTimesValidation(t *testing.T) {
	for _, test := range []struct {
		name     string
		duration float64
		speed    float64
		minutes  int
		interval []SilenceInterval
	}{
		{name: "отрицательная длительность", duration: -1, speed: 1, minutes: 10},
		{name: "нулевая скорость", duration: 100, speed: 0, minutes: 10},
		{name: "недопустимая минута", duration: 100, speed: 1, minutes: 0},
		{name: "недопустимая пауза", duration: 100, speed: 1, minutes: 1, interval: []SilenceInterval{{Start: 5, End: 4}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			intervals := test.interval
			if _, err := CalculateSegmentTimes(test.duration, test.speed, test.minutes, intervals); err == nil {
				t.Fatal("ожидалась ошибка")
			}
		})
	}
}

func TestFormatSegmentTimes(t *testing.T) {
	if got := FormatSegmentTimes([]float64{300, 600.5, 0}); got != "300,600.5,0" {
		t.Fatalf("форматирование: получено %q", got)
	}
	if got := FormatSegmentTimes(nil); got != "" {
		t.Fatalf("пустой список должен дать пустую строку, получено %q", got)
	}
}

func TestBuildSegmentArgs(t *testing.T) {
	want := []string{"-f", "segment", "-segment_times", "300,600.5", "-reset_timestamps", "1"}
	if got := BuildSegmentArgs([]float64{300, 600.5}); !reflect.DeepEqual(got, want) {
		t.Fatalf("аргументы нарезки: получено %v, ожидается %v", got, want)
	}
	if got := BuildSegmentArgs(nil); got != nil {
		t.Fatalf("без точек разреза ожидается nil, получено %v", got)
	}
}
