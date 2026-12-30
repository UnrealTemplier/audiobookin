# Аудиобукин

Аудиобукин — десктопное приложение для Linux и Windows. Оно перекодирует аудиокниги в MP3, выравнивает громкость, изменяет скорость речи, нарезает файл по паузам и сохраняет результаты в папку `Перекодировано`. Исходные файлы не изменяются.

## Подготовка

Нужны Go версии 1.27 или новее, Wails CLI версии 3.2.0 и системные зависимости Wails для графического интерфейса. Установить CLI можно командой:

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0
```

Для встроенного FFmpeg нужно один раз скачать его для вашей операционной системы:

- Linux: `./scripts/fetch-ffmpeg.sh`;
- Windows: `pwsh -File ./scripts/fetch-ffmpeg.ps1`.

## Сборка и запуск

### Linux

```bash
./scripts/fetch-ffmpeg.sh
wails3 build
./bin/AudioBookPrep
```

### Windows

В терминале PowerShell:

```powershell
pwsh -File ./scripts/fetch-ffmpeg.ps1
wails3 build
.\bin\AudioBookPrep.exe
```

Настройки сохраняются в `AudioBookPrep/settings.json` в каталоге пользовательской конфигурации операционной системы.

## Проверка

```bash
go vet ./...
go test -race ./internal/...
go test -v -tags=integration ./...
wails3 build
```

Для интеграционных тестов нужен FFmpeg, доступный в `PATH`. Само приложение использует встроенный бинарник FFmpeg.

## Выпуск релиза

Сначала закоммить изменения и отправить ветку `main` в `origin`. Затем создать целочисленный релизный тег и отправить его:

```bash
git tag v1
git push origin v1
```

Рабочий процесс `release.yml` проверит имя тега, запустит тесты, соберет пакеты Linux и автономный исполняемый файл Windows, создаст `SHA256SUMS.txt` и опубликует релиз на GitHub. Для следующего релиза используйте `v2`, `v3` и далее.
