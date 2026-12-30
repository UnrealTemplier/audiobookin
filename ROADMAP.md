# План разработки (Roadmap): Аудиобукин

> **Правило для агента:** При получении команды «продолжи» найди **первый пункт с `[ ]`**, выполни его строго по `SPEC.md` и `AGENTS.md`, прогони команды проверки, отметь пункт как `[x]` и **обязательно сделай Git-коммит** с указанным сообщением. Один запуск = один шаг. Все коммиты выполняются только в ветке `main`; других веток в репозитории быть не должно.

---

## Шаг 1. Инициализация репозитория и каркаса Wails v3
- [ ] Создать структуру проекта на базе Wails v3 (`wails3 init -n audiobook-prep -t vanilla` или ручная настройка `go.mod` с `go 1.27`, `main.go`, `Taskfile.yml`, `build/`).
- [ ] Настроить `.gitignore` (исключить `internal/ffmpeg/bin/*.gz`, `bin/`, `build/bin/`, `*.exe`, `*.AppImage`, `*.deb`, `*.rpm`, временные аудиофайлы).
- [ ] Создать пустой файл-заглушку `internal/ffmpeg/bin/.gitkeep` и проверить `wails3 doctor` / наличие `go 1.27`.
- **Проверка:** `go mod tidy && go vet ./...`
- **Коммит:** `chore(step-01): init wails v3 project skeleton and gitignore`

## Шаг 2. Скрипты загрузки FFmpeg и подсистема `go:embed`
- [ ] Реализовать `scripts/fetch-ffmpeg.sh` (скачивание `ffmpeg-n9.1-latest-linux64-gpl-9.1.tar.xz` с `FFmpeg-Builds/FFmpeg-Builds`, извлечение только `bin/ffmpeg`, упаковка `gzip -9` в `internal/ffmpeg/bin/ffmpeg_linux_amd64.gz`, идемпотентность).
- [ ] Реализовать `scripts/fetch-ffmpeg.ps1` (скачивание `ffmpeg-n9.1-latest-win64-gpl-9.1.zip` с `FFmpeg-Builds/FFmpeg-Builds`, извлечение только `bin/ffmpeg.exe`, упаковка в `internal/ffmpeg/bin/ffmpeg_windows_amd64.exe.gz`).
- [ ] Реализовать `internal/ffmpeg/embed.go`, `embed_linux.go`, `embed_windows.go` (распаковка по SHA-256 в `os.UserCacheDir()/AudioBookPrep/bin/`, права `0o755` на Linux).
- [ ] Добавить тест `internal/ffmpeg/embed_test.go`, проверяющий распаковку и повторный вызов без перезаписи.
- **Проверка:** `./scripts/fetch-ffmpeg.sh && go vet ./internal/ffmpeg/... && go test -race -v ./internal/ffmpeg/...`
- **Коммит:** `feat(step-02): add ffmpeg fetch scripts and cross-platform go:embed extractor`

## Шаг 3. Конфигурация и автосохранение настроек (`internal/config`)
- [ ] Реализовать `internal/config/options.go` с точными структурами `Settings`, `ProcessOptions`, `InputInfo`, `PreviewResult`, `ProgressEvent` и функцией `DefaultSettings()` + `Validate()` из `SPEC.md`.
- [ ] Реализовать `internal/config/store.go` — загрузка и атомарное сохранение `settings.json` в `os.UserConfigDir()/AudioBookPrep/settings.json` (с фоллбэком на дефолты при отсутствии или повреждении файла).
- [ ] Написать полные unit-тесты `internal/config/store_test.go`.
- **Проверка:** `go vet ./internal/config/... && go test -race -v ./internal/config/...`
- **Коммит:** `feat(step-03): implement config structs, validation and settings persistence`

## Шаг 4. Сборка фильтров FFmpeg и запуск процессов (`internal/ffmpeg`)
- [ ] Реализовать `internal/ffmpeg/proc_unix.go` (`Setpgid: true` + kill `-pid`) и `internal/ffmpeg/proc_windows.go` (`HideWindow: true`).
- [ ] Реализовать `internal/ffmpeg/filters.go`: чистую функцию сборки `-af` строго в порядке `highpass+dynaudnorm` -> `atempo` -> `volume` -> `alimiter` (только при `GainEnabled && GainDB > 0`), сборку аргументов кодирования MP3 и парсер скорости (точка/запятая).
- [ ] Реализовать `internal/ffmpeg/runner.go`: запуск `ffmpeg` с `context.Context`, извлечение длительности из `ffmpeg -i` (без `ffprobe`), стриминг прогресса из `-progress pipe:1`.
- [ ] Написать unit-тесты `internal/ffmpeg/filters_test.go` и `internal/ffmpeg/runner_test.go` (проверка парсинга длительности и `out_time_us`, тест `ffmpeg -version`).
- **Проверка:** `go vet ./internal/ffmpeg/... && go test -race -v ./internal/ffmpeg/...`
- **Коммит:** `feat(step-04): add ffmpeg filter builder, process isolation and progress runner`

## Шаг 5. Алгоритм умной нарезки по паузам (`internal/ffmpeg/silence.go`)
- [ ] Реализовать `internal/ffmpeg/silence.go`:
  - парсинг `silence_start` / `silence_end` из `stderr` фильтра `silencedetect=noise=-35dB:d=0.6`;
  - масштабирование середин пауз на `speed`;
  - выбор оптимальных точек разреза с окном `min(90s, 25% шага)`, фоллбэком без пауз и слиянием короткого хвоста (`<= 1.25 * шага`);
  - форматирование аргумента `-segment_times`.
- [ ] Написать исчерпывающие unit-тесты `internal/ffmpeg/silence_test.go` (паузы в окне, без пауз, с `speed=1.25`, с `speed=0.85`, короткий файл, короткий хвост).
- **Проверка:** `go vet ./internal/ffmpeg/... && go test -race -v ./internal/ffmpeg/...`
- **Коммит:** `feat(step-05): implement silence detection parser and smart split calculator`

## Шаг 6. Метаданные ID3v2 (`go.senan.xyz/taglib`) и именование файлов
- [ ] Добавить зависимость `go.senan.xyz/taglib` в `go.mod`.
- [ ] Реализовать `internal/metadata/tags.go`:
  - генерация финальных имён файлов с ведущими нулями (`001_`, минимум 3 разряда) при `NumberPrefix == true` и без них (с суффиксом `_1`, `_2` при нарезке одного файла) при `NumberPrefix == false`;
  - обязательная запись `taglib.TrackNumber` (`1/N`, `2/N`, ...) для всех выходных MP3 через `taglib.WriteTags(..., 0)`.
- [ ] Реализовать `internal/platform/open_unix.go` (`xdg-open`) и `internal/platform/open_windows.go` (`explorer.exe`).
- [ ] Написать unit-тесты `internal/metadata/tags_test.go` (проверка имён для 5, 100 и 1050 треков; запись и обратное чтение `TRACKNUMBER`).
- **Проверка:** `go vet ./internal/metadata/... ./internal/platform/... && go test -race -v ./internal/metadata/...`
- **Коммит:** `feat(step-06): add id3v2 track tagging via go-taglib and cross-platform folder opener`

## Шаг 7. Поиск файлов, натуральная сортировка и основной конвейер (`internal/processor`)
- [ ] Реализовать `internal/processor/files.go`: рекурсивный сбор поддерживаемых аудиофайлов, натуральная сортировка имён, игнорирование подпапки `Перекодировано`, сбор `InputInfo`.
- [ ] Реализовать `internal/processor/pipeline.go`:
  - создание подпапки `Перекодировано` рядом с исходником без изменения оригиналов;
  - обработка одиночного файла и пакетной папки (с нарезкой по паузам и без);
  - отправка событий `ProgressEvent` на русском языке;
  - корректная отмена по `context.Context` с очисткой недописанных временных файлов.
- [ ] Написать `internal/processor/files_test.go` и интеграционный тест `internal/processor/pipeline_integration_test.go` (`//go:build integration`) на синтетическом WAV-файле из `lavfi` (включая проверку `ReadProperties`/`ReadTags` через `go.senan.xyz/taglib` и тест отмены контекста).
- **Проверка:** `go vet ./... && go test -race -v ./internal/... && go test -v -tags=integration ./internal/processor/...`
- **Коммит:** `feat(step-07): implement audio processing pipeline and integration tests`

## Шаг 8. Интерактивный 15-секундный A/B предпросмотр (`internal/processor/preview.go`)
- [ ] Реализовать `internal/processor/preview.go`: быстрая вырезка 15-секундного оригинала (`-ss` до `-i`, 128k MP3) и обработанного варианта (с активными фильтрами, скоростью, битрейтом и каналами) с возвратом `PreviewResult` в Base64.
- [ ] Добавить интеграционный тест предпросмотра в `internal/processor/preview_integration_test.go` (`//go:build integration`).
- **Проверка:** `go vet ./... && go test -v -tags=integration ./internal/processor/...`
- **Коммит:** `feat(step-08): implement 15-second A/B audio preview generator`

## Шаг 9. Сервис Wails v3 и привязка бэкенда (`service.go`, `main.go`)
- [ ] Реализовать `service.go` как сервис Wails v3 с методами:
  - `LoadSettings() (config.Settings, error)` / `SaveSettings(s config.Settings) error`
  - `SelectFile() (config.InputInfo, error)` / `SelectFolder() (config.InputInfo, error)` / `InspectPath(path string) (config.InputInfo, error)`
  - `GeneratePreview(opts config.ProcessOptions, positionSec float64) (config.PreviewResult, error)`
  - `StartProcessing(opts config.ProcessOptions) error` / `CancelProcessing() error`
  - `OpenOutputFolder(path string) error`
  - `ServiceShutdown()` — отмена активной задачи и очистка ресурсов.
- [ ] Настроить `main.go` (окно с удобными размерами, русским заголовком, поддержкой Drag-and-Drop файлов, генерацией событий прогресса `processing:progress`).
- [ ] Сгенерировать фронтенд-биндинги (`wails3 generate bindings`).
- **Проверка:** `go vet ./... && go test -race ./internal/... && wails3 build`
- **Коммит:** `feat(step-09): wire wails v3 service, dialogs, events and lifecycle shutdown`

## Шаг 10. Фронтенд: русский интерфейс для пожилого пользователя (`frontend/`)
- [ ] Сверстать `frontend/index.html` и `frontend/style.css`:
  - крупная зона Drag-and-Drop + кнопки «Выбрать файл» и «Выбрать папку»;
  - 6 строк настроек строго по `SPEC.md` (слева крупный серо-зелёный переключатель, справа параметры, приглушаемые при выключении);
  - шкала громкости от `-12` до `+12` дБ с делениями, центром `0` и кнопкой сброса;
  - селекты скорости (без буквы `x`) и длительности частей с полем ручного ввода справа (автопереключение на «Своя»/«Свой» при вводе);
  - блок предпросмотра: ползунок позиции (по умолчанию 25%), кнопка «Послушать отрывок (15 сек)», переключатель A/B «Как было» / «Как станет» с HTML5-плеером;
  - крупная зелёная кнопка «Сделать», прогресс-бар с русскими этапами, красная кнопка «Отмена», финальная кнопка «Открыть папку с готовой книгой».
- [ ] Реализовать `frontend/main.js`:
  - загрузка сохранённых настроек при старте и автосохранение при изменениях;
  - валидация ручной скорости (точка/запятая, `0.5..2.0`) и минут (`1..180`);
  - синхронизация времени воспроизведения при переключении A/B с учётом скорости;
  - подписка на события прогресса Wails v3 и Drag-and-Drop.
- **Проверка:** `wails3 build` (без ошибок компиляции и упаковки ассетов).
- **Коммит:** `feat(step-10): build accessible russian frontend UI and A/B preview player`

## Шаг 11. Конфигурация упаковки Linux/Windows и GitHub Actions CI/CD
- [ ] Настроить `build/linux/` (`.desktop`, иконка, задачи сборки `AppImage`, `.deb`, `.rpm` в `Taskfile.yml`) и `build/windows/` (иконка, автономный `AudioBookPrep.exe`).
- [ ] Создать `.github/workflows/ci.yml` (матрица `ubuntu-latest` + `windows-latest`, Go 1.27, кэш FFmpeg, `go vet`, unit + integration тесты, `wails3 build`).
- [ ] Создать `.github/workflows/release.yml` (релиз при `push` нового тега `v1`, `v2`, ...: тесты -> сборка Linux AppImage/deb/rpm и Windows exe -> `SHA256SUMS.txt` -> GitHub Release).
- **Проверка:** проверка валидности YAML, локальная сборка на Linux (`wails3 build` и `wails3 package` для Linux-форматов, если доступны инструменты упаковки) + прогон всех тестов.
- **Коммит:** `ci(step-11): add linux/windows packaging config and github actions workflows`

## Шаг 12. Финальная проверка, кросс-компиляция и документация запуска
- [ ] Провести полный прогон: `go vet ./...`, `go test -race ./internal/...`, `go test -v -tags=integration ./...`.
- [ ] Проверить, что приложение корректно запускается на Linux, сохраняет/восстанавливает `settings.json`, обрабатывает тестовый аудиофайл в `Перекодировано` и открывает папку через `xdg-open`.
- [ ] Добавить краткий `README.md` на русском языке: как собрать локально на Linux/Windows и как выпустить релиз через `git tag v1 && git push origin v1`.
- **Проверка:** все тесты и сборка полностью зелёные, `git status` чист.
- **Коммит:** `docs(step-12): add readme and complete final verification`
