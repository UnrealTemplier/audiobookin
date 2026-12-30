package ffmpeg

import (
	"reflect"
	"testing"

	"audiobook-prep/internal/config"
)

func TestBuildFilterChain(t *testing.T) {
	tests := []struct {
		name   string
		change func(*config.Settings)
		want   string
	}{
		{
			name: "только нормализация",
			change: func(settings *config.Settings) {
				settings.SpeedEnabled = false
				settings.GainEnabled = false
			},
			want: normalizationFilter,
		},
		{
			name: "все фильтры по порядку",
			change: func(settings *config.Settings) {
				settings.Normalize = true
				settings.SpeedEnabled = true
				settings.Speed = 1.25
				settings.GainEnabled = true
				settings.GainDB = 3
			},
			want: normalizationFilter + ",atempo=1.25,volume=3dB," + limiterFilter,
		},
		{
			name: "отрицательное усиление без ограничителя",
			change: func(settings *config.Settings) {
				settings.Normalize = false
				settings.SpeedEnabled = false
				settings.GainEnabled = true
				settings.GainDB = -4
			},
			want: "volume=-4dB",
		},
		{
			name: "выключенное усиление игнорирует положительное значение",
			change: func(settings *config.Settings) {
				settings.Normalize = false
				settings.SpeedEnabled = false
				settings.GainEnabled = false
				settings.GainDB = 8
			},
			want: "",
		},
		{
			name: "единичная скорость пропущена",
			change: func(settings *config.Settings) {
				settings.Normalize = false
				settings.SpeedEnabled = true
				settings.Speed = 1
				settings.GainEnabled = false
			},
			want: "",
		},
		{
			name: "нулевое усиление пропущено",
			change: func(settings *config.Settings) {
				settings.Normalize = false
				settings.SpeedEnabled = false
				settings.GainEnabled = true
				settings.GainDB = 0
			},
			want: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings := config.DefaultSettings()
			test.change(&settings)
			if got := BuildFilterChain(settings); got != test.want {
				t.Fatalf("цепочка фильтров: получено %q, ожидается %q", got, test.want)
			}
		})
	}
}

func TestBuildFilterArgs(t *testing.T) {
	settings := config.DefaultSettings()
	settings.Normalize = false
	settings.SpeedEnabled = false
	settings.GainEnabled = false
	if got := BuildFilterArgs(settings); got != nil {
		t.Fatalf("при пустой цепочке ожидаются nil, получено %v", got)
	}

	settings.GainEnabled = true
	settings.GainDB = 2
	want := []string{"-af", "volume=2dB," + limiterFilter}
	if got := BuildFilterArgs(settings); !reflect.DeepEqual(got, want) {
		t.Fatalf("аргументы фильтра: получено %v, ожидается %v", got, want)
	}
}

func TestBuildEncodingArgs(t *testing.T) {
	settings := config.DefaultSettings()
	settings.CompressEnabled = true
	settings.BitrateKbps = 64
	settings.Mono = true
	wantCompressed := []string{"-c:a", "libmp3lame", "-b:a", "64k", "-ac", "1"}
	if got := BuildEncodingArgs(settings); !reflect.DeepEqual(got, wantCompressed) {
		t.Fatalf("аргументы сжатия: получено %v, ожидается %v", got, wantCompressed)
	}

	settings.Mono = false
	wantStereo := []string{"-c:a", "libmp3lame", "-b:a", "64k", "-ac", "2"}
	if got := BuildEncodingArgs(settings); !reflect.DeepEqual(got, wantStereo) {
		t.Fatalf("аргументы стерео: получено %v, ожидается %v", got, wantStereo)
	}

	settings.CompressEnabled = false
	wantQuality := []string{"-c:a", "libmp3lame", "-q:a", "2"}
	if got := BuildEncodingArgs(settings); !reflect.DeepEqual(got, wantQuality) {
		t.Fatalf("аргументы качества: получено %v, ожидается %v", got, wantQuality)
	}
}

func TestParseSpeed(t *testing.T) {
	valid := map[string]float64{
		"1.25":     1.25,
		"1,3":      1.3,
		" 0,85 ":   0.85,
		"2":        2,
		"0.5":      0.5,
		"1,000001": 1.000001,
	}
	for input, want := range valid {
		got, err := ParseSpeed(input)
		if err != nil {
			t.Errorf("ParseSpeed(%q) вернул ошибку: %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("ParseSpeed(%q): получено %v, ожидается %v", input, got, want)
		}
	}

	for _, input := range []string{"", "abc", "0.49", "2.01", "NaN", "Inf", "1,2,3"} {
		if _, err := ParseSpeed(input); err == nil {
			t.Errorf("ParseSpeed(%q) должен вернуть ошибку", input)
		}
	}
}
