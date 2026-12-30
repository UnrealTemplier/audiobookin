# Техническое задание: Аудиобукин

## 1. Цель и концепция
Кроссплатформенное десктопное приложение для **Linux (x86_64)** и **Windows 10/11 (x86_64)**, распространяемое в виде автономного исполняемого файла без внешних зависимостей (AppImage + `.deb`/`.rpm` для Linux; один автономный `.exe` для Windows).

Назначение — подготовка любительских аудиокниг к комфортному прослушиванию на телефоне: перекодирование в MP3, сжатие битрейта, выравнивание громкости, точная подстройка гейна, изменение скорости речи без искажения тембра, умная нарезка по паузам и корректная нумерация треков.

Целевая аудитория — пожилой пользователь с базовыми навыками ПК:
- Интерфейс полностью на русском языке, без английских терминов и вложенных меню.
- Одно главное окно, крупные контрастные элементы, предсказуемые значения по умолчанию.
- Все последние настройки автоматически сохраняются и восстанавливаются при следующем запуске.

---

## 2. Технологический стек (фиксированные версии и источники)

| Компонент | Выбор | Источник / версия |
|---|---|---|
| **Язык бэкенда** | Go | **Go 1.27** (`1.27.5` или новее, `go 1.27` в `go.mod`) |
| **Десктоп-фреймворк** | **Wails v3** | `v3.2.0` или новее (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`) |
| **Фронтенд** | Vanilla HTML + CSS + JS | Без фреймворков и сборщиков (шаблон `wails3 init -t vanilla`), типизированные JS-биндинги генерируются через `wails3 generate bindings` |
| **Аудиодвижок** | FFmpeg (static GPL) | **Единый источник:** `https://github.com/FFmpeg-Builds/FFmpeg-Builds` (ветка релиза `n9.1`, статическая сборка GPL) |
| **Запись/чтение метаданных** | `go-taglib` (TagLib v2 в Wasm, без CGo) | **`go.senan.xyz/taglib`** (`https://github.com/sentriz/go-taglib`) |
| **Платформы разработки и релиза** | Linux (разработка: Fedora 44/45 KDE, совместимость с любым Linux glibc >= 2.28) + Windows 10/11 | Linux: `AppImage`, `.deb`, `.rpm`; Windows: одиночный `.exe` |

### 2.1. Точные URL и встраивание FFmpeg
Используется **только** репозиторий `https://github.com/FFmpeg-Builds/FFmpeg-Builds` (тег `latest`, стабильная ветка `n9.1`):
- **Linux x86_64:** `https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/ffmpeg-n9.1-latest-linux64-gpl-9.1.tar.xz`
  - Из архива извлекается **только** бинарник `bin/ffmpeg` (`ffprobe` и `ffplay` отбрасываются).
  - Сжимается `gzip -9` в `internal/ffmpeg/bin/ffmpeg_linux_amd64.gz`.
- **Windows x86_64:** `https://github.com/FFmpeg-Builds/FFmpeg-Builds/releases/download/latest/ffmpeg-n9.1-latest-win64-gpl-9.1.zip`
  - Из архива извлекается **только** бинарник `bin/ffmpeg.exe`.
  - Сжимается `gzip` в `internal/ffmpeg/bin/ffmpeg_windows_amd64.exe.gz`.
- Файлы `internal/ffmpeg/bin/*.gz` **не коммитятся в Git** (добавлены в `.gitignore`), создаются скриптами `scripts/fetch-ffmpeg.sh` (Linux) и `scripts/fetch-ffmpeg.ps1` (Windows).
- Встраивание выполняется через `go:embed` с build-тегами (`embed_linux.go` и `embed_windows.go`).
- При запуске приложения вычисляется SHA-256 встроенного `.gz` (первые 12 hex-символов), бинарник распаковывается в:
  - `filepath.Join(userCacheDir, "AudioBookPrep", "bin", "ffmpeg_<hash>")` (`.exe` на Windows).
  - На Linux обязательно выставляются права `0o755`.
  - Если файл уже существует и его размер больше 0 — распаковка пропускается.

### 2.2. Кроссплатформенное управление процессами и ОС
- **Windows (`proc_windows.go`, `//go:build windows`):**
  - Все запуски `ffmpeg` обязаны скрывать окно консоли: `cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}`.
  - При отмене контекста завершать процесс `ffmpeg` немедленно (через `exec.CommandContext` + принудительный `Kill` при необходимости).
  - Открытие папки с результатом: `explorer.exe <path>`.
- **Linux (`proc_unix.go`, `//go:build !windows`):**
  - Запускать `ffmpeg` в отдельной группе процессов: `cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}`.
  - При отмене или закрытии приложения завершать всю группу процессов `syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)`, чтобы не оставалось «подвисших» процессов `ffmpeg`.
  - Открытие папки с результатом: `xdg-open <path>`.
- **Потокобезопасность и graceful shutdown:**
  - Вся обработка выполняется в фоновых горутинах с `context.Context`. UI никогда не блокируется.
  - При закрытии окна приложения (`ServiceShutdown` в Wails v3) активная задача немедленно отменяется, временные файлы предпросмотра очищаются.

---

## 3. Функциональные требования

### 3.1. Загрузка исходников и сохранение результата
- **Поддерживаемые входные файлы:** `.mp3`, `.m4a`, `.m4b`, `.ogg`, `.opus`, `.wav`, `.flac`, `.wma`, `.aac`, `.mp4`, `.mkv` (без учёта регистра).
- **Способы выбора:**
  - Перетаскивание (Drag-and-Drop) файла или папки прямо на окно приложения (нативный file drop Wails v3).
  - Клик по зоне выбора: отдельные крупные кнопки **«Выбрать файл»** и **«Выбрать папку»** (через нативные диалоги Wails v3 `app.Dialog.OpenFile()`).
- **При выборе папки:** рекурсивный поиск всех поддерживаемых аудиофайлов с натуральной сортировкой имён (`Глава 2` идёт перед `Глава 10`).
- **Формат вывода:** всегда **MP3** (`libmp3lame`), отдельной настройки формата в интерфейсе нет.
- **Папка сохранения:** автоматически создаётся подпапка **`Перекодировано`** рядом с выбранным файлом (или внутри выбранной папки). Исходные файлы никогда не изменяются и не удаляются.
- **Завершение:** по окончании обработки отображается крупная кнопка **«Открыть папку с готовой книгой»**.

### 3.2. Сохранение настроек по умолчанию
- Путь к файлу настроек: `filepath.Join(userConfigDir, "AudioBookPrep", "settings.json")` (через `os.UserConfigDir()`: `~/.config/AudioBookPrep/settings.json` на Linux, `%APPDATA%\AudioBookPrep\settings.json` на Windows).
- При старте приложения `settings.json` автоматически загружается и применяется к интерфейсу. Если файл отсутствует или повреждён — используются значения по умолчанию из таблицы ниже.
- При любом изменении настройки пользователем (с дебаунсом ~300 мс) или при нажатии кнопки **«Сделать»** настройки сохраняются в `settings.json` (атомарная запись через временный файл + rename). Поле `InputPath` в `settings.json` не сохраняется (или сбрасывается при старте).

### 3.3. Настройки обработки (UI-паттерн: переключатель слева — параметры справа)
Каждая строка настроек имеет слева крупный переключатель (выключен — серый, включён — ярко-зелёный), а справа — элементы управления этого пункта. При выключенном переключателе правая часть визуально приглушается и становится неактивной.

| № | Пункт (слева) | По умолч. | Элементы управления (справа) | Поведение в FFmpeg / Go |
|---|---|---|---|---|
| 1 | **Сжать для телефона** | Вкл | Битрейт (select): `32`, `48`, **`64`**, `96`, `128` кбит/с. Каналы (radio/toggle): **`Моно`** / `Стерео`. | Вкл: `-c:a libmp3lame -b:a <kbps>k -ac <1 или 2>`. Выкл: `-c:a libmp3lame -q:a 2` (высокое качество VBR, исходное число каналов). |
| 2 | **Выровнять громкость** | Вкл | Подпись: «Убирает перепады и тихую речь». | Фильтр: `highpass=f=80,dynaudnorm=f=300:g=21:p=0.9:m=6:r=0.22:s=5`. |
| 3 | **Громкость (подстройка)** | Вкл (`0` дБ) | Ползунок слева направо со шкалой и видимыми делениями от **`-12`** до **`+12` дБ**, шаг **`1` дБ**, центр **`0`**, подпись текущего значения (`+3 дБ` / `0 дБ` / `-4 дБ`) и кнопка сброса в `0`. | Применяется **после** нормализации и изменения скорости: `volume=<N>dB` (если `N != 0`). Если `N > 0`, в конец цепи автоматически добавляется лимитер `alimiter=level_in=1:level_out=1:limit=0.95:attack=5:release=50` для защиты от клиппинга. Если переключатель выключен — гейн и лимитер не применяются. |
| 4 | **Скорость речи** | Выкл | Select (без буквы `x`): `0.85`, `0.9`, `1.1`, **`1.25`**, `1.5`, `Своя` + пустое текстовое поле ввода справа. | При вводе текста в поле справа select автоматически переключается на `Своя`. Допускаются точка и запятая (`1,3` -> `1.3`). Диапазон валидации: `[0.5, 2.0]`. Фильтр: `atempo=<val>` (применяется, если `val != 1.0`). |
| 5 | **Разбить на части (по паузам)** | Вкл | Select: `5`, `10`, `15`, **`20`**, `30` мин, `Свой` + пустое текстовое поле ввода справа. | При вводе текста в поле справа select автоматически переключается на `Свой`. Валидация: целое число `[1, 180]`. Нарезка по паузам (раздел 4.2). |
| 6 | **Нумерация в именах файлов** | Вкл | Подпись: «Добавлять 001_, 002_ в начало имени». | Вкл: `001_Название.mp3` (ширина нулей по общему числу выходных файлов, минимум 3 цифры). Выкл: при обработке папки сохраняется оригинальное имя, при нарезке файла добавляется суффикс `_1`, `_2` в конец для предотвращения коллизий. **Метаданные трека (`TRACKNUMBER` = `1/N`, `2/N`) записываются всегда**, независимо от этой галочки. |

### 3.4. Интерактивный предпросмотр (A/B-тест)
Доступен сразу после выбора файла (или первого аудиофайла из выбранной папки):
- **Ползунок позиции по книге:** от `00:00:00` до полной длительности файла (по умолчанию ставится на **25%** длительности, чтобы пропустить вступление и тишину). Отображается текущая метка времени и общая длительность.
- **Кнопка «Послушать отрывок (15 сек)»:** генерирует два 15-секундных MP3-фрагмента с выбранной позиции:
  1. **«Как было»** — оригинал с той же позиции без фильтров (`-c:a libmp3lame -b:a 128k`).
  2. **«Как станет»** — тот же фрагмент с текущей активной цепочкой фильтров, скоростью, битрейтом и каналами.
- **Переключатель A/B:** две крупные кнопки **«Как было»** и **«Как станет»** + HTML5-плеер. При переключении во время воспроизведения позиция синхронизируется с учётом коэффициента скорости `speed`.

### 3.5. Главные кнопки и прогресс
- Одна крупная зелёная кнопка **«Сделать»**.
- Во время выполнения: крупный прогресс-бар (`0–100%`), понятный статус этапа на русском языке («Ищу паузы для нарезки…», «Обрабатываю файл 2 из 5…», «Записываю номера треков…») и красная кнопка **«Отмена»**.

---

## 4. Техническая архитектура и DSP-конвейер

### 4.1. Строгий порядок фильтров (`-af`)
Включать только активные звенья в указанном порядке:
1. `highpass=f=80,dynaudnorm=f=300:g=21:p=0.9:m=6:r=0.22:s=5` *(если `Normalize == true`)*
2. `atempo=<speed>` *(если `SpeedEnabled == true` и `math.Abs(speed - 1.0) > 1e-6`)*
3. `volume=<gain>dB` *(если `GainEnabled == true` и `GainDB != 0`)*
4. `alimiter=level_in=1:level_out=1:limit=0.95:attack=5:release=50` *(если `GainEnabled == true` и `GainDB > 0`)*

### 4.2. Алгоритм умной нарезки по паузам (с учётом `atempo`)
1. Извлечь длительность входного файла `durationSec` из вывода `ffmpeg -i <in>` (без `ffprobe`).
2. Вычислить ожидаемую выходную длительность `outDuration = durationSec / speed` (`speed = 1.0`, если скорость выключена).
3. Если `SplitEnabled == false` или `outDuration <= float64(SplitMinutes*60)` — нарезка не выполняется, кодируется один файл.
4. Иначе выполнить быстрый проход поиска пауз:
   `ffmpeg -i <in> -af silencedetect=noise=-35dB:d=0.6 -f null -`
5. Распарсить из `stderr` все пары `silence_start` / `silence_end`, вычислить середину каждой паузы: `mid = (start + end) / 2`.
6. Пересчитать середины в выходной таймлайн: `scaledMid = mid / speed`.
7. Выбрать точки разреза, начиная с `cursor = 0.0`, шаг `targetStep = float64(SplitMinutes * 60)`:
   - Пока `outDuration - cursor > targetStep * 1.25`:
     - `ideal = cursor + targetStep`
     - Полуширина окна поиска: `window = min(90.0, targetStep * 0.25)`
     - Найти ближайшую к `ideal` точку `scaledMid` в диапазоне `[ideal - window, ideal + window]`.
     - Если найдена — добавить `scaledMid` в список точек и установить `cursor = scaledMid`.
     - Если не найдена — добавить `ideal` и установить `cursor = ideal`.
   - Последний остаток (`<= 1.25 * targetStep`) присоединяется к последнему фрагменту, чтобы не создавать короткие хвосты.
8. Запустить кодирование с `-f segment -segment_times <t1,t2,...> -reset_timestamps 1` во временные имена внутри `Перекодировано`, затем выполнить финальное переименование и проставление тегов.
9. **Прогресс:** передавать `-progress pipe:1 -nostats`, читать `out_time_us` построчно из `stdout`, вычислять процент относительно `outDuration * 1e6`.

### 4.3. Запись ID3v2-тегов через `go.senan.xyz/taglib`
После кодирования и переименования всех выходных MP3-файлов (`total = len(files)`):
- Для каждого файла с 1-based индексом `i`:
  ```go
  err := taglib.WriteTags(filePath, map[string][]string{
      taglib.TrackNumber: {fmt.Sprintf("%d/%d", i, total)},
  }, 0)
  ```
- Флаг `0` сохраняет все существующие теги (название книги, автор, обложка) и обновляет только `TRACKNUMBER` (ID3v2 `TRCK`).

---

## 5. Структура проекта

```text
audiobook-prep/
├── .github/
│   └── workflows/
│       ├── ci.yml                     # Матрица Linux + Windows: тесты и проверка сборки
│       └── release.yml                # Релиз по push тега v1, v2, ...: AppImage, .deb, .rpm, .exe + SHA256SUMS
├── scripts/
│   ├── fetch-ffmpeg.sh                # Скачивание и gzip FFmpeg n9.1 для Linux x86_64
│   └── fetch-ffmpeg.ps1               # Скачивание и gzip FFmpeg n9.1 для Windows x86_64
├── internal/
│   ├── config/
│   │   ├── options.go                 # Структуры Settings, ProcessOptions, PreviewResult, ProgressEvent
│   │   └── store.go                   # Загрузка/сохранение settings.json (os.UserConfigDir)
│   ├── ffmpeg/
│   │   ├── bin/
│   │   │   └── .gitkeep               # *.gz игнорируются в .gitignore
│   │   ├── embed.go                   # Общая логика распаковки gzip + SHA-256 кеширование
│   │   ├── embed_linux.go             # //go:build linux  -> go:embed bin/ffmpeg_linux_amd64.gz
│   │   ├── embed_windows.go           # //go:build windows -> go:embed bin/ffmpeg_windows_amd64.exe.gz
│   │   ├── proc_unix.go               # //go:build !windows -> Setpgid + kill process group
│   │   ├── proc_windows.go            # //go:build windows  -> HideWindow
│   │   ├── runner.go                  # Запуск ffmpeg, парсинг длительности, стриминг прогресса
│   │   ├── filters.go                 # Чистая сборка -af и аргументов FFmpeg + парсинг скорости
│   │   └── silence.go                 # Парсинг silencedetect и расчёт точек segment_times
│   ├── metadata/
│   │   └── tags.go                    # Запись TRACKNUMBER через go.senan.xyz/taglib и переименование
│   ├── platform/
│   │   ├── open_unix.go               # xdg-open
│   │   └── open_windows.go            # explorer.exe
│   └── processor/
│       ├── files.go                   # Поиск аудиофайлов и натуральная сортировка
│       ├── pipeline.go                # Оркестратор обработки, прогресс, отмена
│       └── preview.go                 # Генерация 15-сек A/B фрагментов
├── frontend/
│   ├── index.html                     # Одноэкранный русский интерфейс
│   ├── style.css                      # Крупные шрифты, высокий контраст, серо-зелёные тумблеры
│   └── main.js                        # Логика пресетов, автопереключение Свой/Своя, A/B-плеер, Wails v3 bindings
├── build/                             # Конфиги упаковки Wails v3 (linux: AppImage/deb/rpm, windows: exe)
├── service.go                         # Wails v3 Service (методы бэкенда, события, ServiceShutdown)
├── main.go                            # Инициализация Wails v3 application.New(...)
├── Taskfile.yml                       # Конфиг сборки Wails v3
├── go.mod
├── SPEC.md
├── AGENTS.md
├── GEMINI.md
└── ROADMAP.md
```

### 5.1. Контракт структур (`internal/config/options.go`)
```go
package config

type Settings struct {
	CompressEnabled bool    `json:"compressEnabled"`
	BitrateKbps     int     `json:"bitrateKbps"`  // 32, 48, 64, 96, 128
	Mono            bool    `json:"mono"`
	Normalize       bool    `json:"normalize"`
	GainEnabled     bool    `json:"gainEnabled"`
	GainDB          int     `json:"gainDB"`       // -12 .. +12
	SpeedEnabled    bool    `json:"speedEnabled"`
	Speed           float64 `json:"speed"`        // 0.5 .. 2.0
	SplitEnabled    bool    `json:"splitEnabled"`
	SplitMinutes    int     `json:"splitMinutes"` // 1 .. 180
	NumberPrefix    bool    `json:"numberPrefix"`
}

type ProcessOptions struct {
	InputPath string `json:"inputPath"`
	Settings
}

type InputInfo struct {
	InputPath       string  `json:"inputPath"`
	IsDir           bool    `json:"isDir"`
	FileCount       int     `json:"fileCount"`
	FirstFileName   string  `json:"firstFileName"`
	FirstFilePath   string  `json:"firstFilePath"`
	DurationSeconds float64 `json:"durationSeconds"`
	OutputDir       string  `json:"outputDir"`
}

type PreviewResult struct {
	OriginalBase64  string  `json:"originalBase64"`
	ProcessedBase64 string  `json:"processedBase64"`
	ActualPosition  float64 `json:"actualPosition"`
	EffectiveSpeed  float64 `json:"effectiveSpeed"`
}

type ProgressEvent struct {
	Stage       string  `json:"stage"`       // Текст этапа на русском
	Percent     float64 `json:"percent"`     // 0 .. 100
	CurrentFile int     `json:"currentFile"`
	TotalFiles  int     `json:"totalFiles"`
	Done        bool    `json:"done"`
	OutputDir   string  `json:"outputDir"`
	Error       string  `json:"error,omitempty"`
}
```

---

## 6. Верификация и автоматическое тестирование

### 6.1. Unit-тесты (`go test -race ./internal/...`)
Должны проходить без вызова реального `ffmpeg`:
- `internal/config/store_test.go`: сохранение/загрузка `settings.json`, значения по умолчанию при отсутствии файла, восстановление дефолтов при битом JSON, валидация границ значений.
- `internal/ffmpeg/filters_test.go`: все комбинации опций; порядок `dynaudnorm` -> `atempo` -> `volume` -> `alimiter`; наличие `alimiter` строго при `GainEnabled && GainDB > 0`; отсутствие `alimiter` при `GainDB <= 0`; парсинг скорости с точкой и запятой.
- `internal/ffmpeg/silence_test.go`: парсинг `silencedetect`; пересчёт на `speed`; выбор ближайшей паузы в окне; фоллбэк без пауз; слияние короткого хвоста.
- `internal/metadata/tags_test.go`: формирование имён с ведущими нулями (`001_`, `0001_` при >= 1000 файлов) и без них; запись и обратное чтение `taglib.TrackNumber` на тестовом MP3.
- `internal/processor/files_test.go`: натуральная сортировка (`Глава 2.mp3` перед `Глава 10.mp3`), фильтрация расширений, игнорирование папки `Перекодировано` при повторном запуске на той же папке.

### 6.2. Интеграционные тесты (`go test -v -tags=integration ./...`)
Не требуют коммитить аудиофайлы в Git:
1. Тест синтезирует 45-секундный WAV-файл через `ffmpeg -f lavfi` (чередование тона 440 Гц разной амплитуды и пауз тишины 1 сек).
2. Прогоняет полный `pipeline.Run()` с активными опциями (`64k`, `Mono`, `Normalize=true`, `GainEnabled=true`, `GainDB=+3`, `SpeedEnabled=true`, `Speed=1.25`, `SplitEnabled=true`, `SplitMinutes=1` или короткий тестовый порог).
3. Проверяет через `go.senan.xyz/taglib` (`ReadProperties` и `ReadTags`):
   - Создана папка `Перекодировано`, исходный WAV не изменён.
   - Выходные файлы — валидные MP3 (моно, ~64 кбит/с).
   - У каждого файла записан корректный тег `TRACKNUMBER` (`1/N`, `2/N`, ...).
4. Тест предпросмотра: проверяет, что `preview.Generate()` возвращает непустые валидные MP3 в Base64 для обоих вариантов A/B.
5. Тест отмены: отменяет `context.Context` в середине кодирования и проверяет, что `Run()` завершается ошибкой `context.Canceled` и процесс `ffmpeg` не остаётся в живых.

---

## 7. CI/CD (GitHub Actions)

### Правила коммитов, тегов и действий

- Сообщения коммитов пишутся на английском языке в соответствии с [Conventional Commits](https://www.conventionalcommits.org/): `type(scope): description`.
- Релизные теги имеют только целочисленный номер: `v1`, `v2`, `v3` и далее. Теги `v1.0.0` и другие дробные варианты не используются.
- Релизный рабочий процесс запускается при `push` нового релизного тега. Для запуска использовать `on.push.tags` с фильтром `v*`, а перед сборкой проверять `github.ref_name` по регулярному выражению `^v[0-9]+$`, чтобы отклонить неподходящие теги.
- Перед созданием или обновлением рабочих процессов проверять актуальные версии Actions на официальных страницах GitHub. По состоянию на 2026-12-30 проверены: [actions/checkout v7.0.1](https://github.com/actions/checkout/releases/tag/v7.0.1), [actions/setup-go v7.1.0](https://github.com/actions/setup-go/releases/tag/v7.1.0) и [softprops/action-gh-release v3.1.1](https://github.com/softprops/action-gh-release/releases/tag/v3.1.1).

### `.github/workflows/ci.yml`
- Триггеры: `push` и `pull_request` в `main`.
- Матрица ОС: `ubuntu-latest` и `windows-latest`.
- Шаги:
  1. `actions/checkout@v7.0.1`, `actions/setup-go@v7.1.0` (`go-version: '1.27'`).
  2. На Linux: установка системных зависимостей Wails v3 (`libgtk-3-dev`, `libwebkit2gtk-4.1-dev`, `pkg-config`).
  3. Кэширование и запуск `scripts/fetch-ffmpeg.sh` (Linux) или `scripts/fetch-ffmpeg.ps1` (Windows).
  4. `go vet ./...`
  5. `go test -race -v ./internal/...`
  6. `go test -v -tags=integration ./...`
  7. Установка `wails3` и проверочная сборка `wails3 build`.

### `.github/workflows/release.yml`
- Триггер: `push` нового релизного тега `v1`, `v2`, ...; перед сборкой обязательна проверка `github.ref_name` по регулярному выражению `^v[0-9]+$`.
- Задача 1 (`test`): запускает полный набор модульных и интеграционных тестов на `ubuntu-latest` и `windows-latest`.
- Задача 2 (`build-linux`, `needs: test`, `ubuntu-latest`):
  - Скачивает Linux FFmpeg -> `ffmpeg_linux_amd64.gz`.
  - Собирает пакеты через `wails3 package` (`.AppImage`, `.deb`, `.rpm`).
  - Загружает артефакты.
- Задача 3 (`build-windows`, `needs: test`, `windows-latest`):
  - Скачивает Windows FFmpeg -> `ffmpeg_windows_amd64.exe.gz`.
  - Собирает единый автономный `AudioBookPrep.exe` (`wails3 build`).
  - Загружает артефакт.
- Задача 4 (`publish`, `needs: [build-linux, build-windows]`):
  - Генерирует `SHA256SUMS.txt` для всех релизных файлов.
  - Публикует релиз GitHub через `softprops/action-gh-release@v3.1.1`.
