package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"audiobook-prep/internal/config"
	"audiobook-prep/internal/platform"
	"audiobook-prep/internal/processor"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	progressEventName      = "processing:progress"
	inputSelectedEventName = "input:selected"
	inputErrorEventName    = "input:error"
	audioFileFilter        = "*.mp3;*.m4a;*.m4b;*.ogg;*.opus;*.wav;*.flac;*.wma;*.aac;*.mp4;*.mkv"
)

func init() {
	application.RegisterEvent[config.ProgressEvent](progressEventName)
}

// serviceOperation описывает фоновую задачу и позволяет дождаться её очистки
// при закрытии приложения.
type serviceOperation struct {
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

// Service предоставляет фронтенд методы работы с настройками, файлами и обработкой.
type Service struct {
	app *application.App

	mu         sync.Mutex
	appContext context.Context
	stopping   bool
	processing *serviceOperation
	preview    *serviceOperation
}

// ServiceStartup сохраняет контекст приложения для фоновых задач.
func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	s.appContext = ctx
	s.stopping = false
	s.mu.Unlock()
	return nil
}

// ServiceShutdown отменяет активные задачи и ждёт их завершения, чтобы
// временные файлы были удалены до закрытия приложения.
func (s *Service) ServiceShutdown() error {
	s.mu.Lock()
	s.stopping = true
	processing := s.processing
	preview := s.preview
	s.mu.Unlock()

	for _, operation := range []*serviceOperation{processing, preview} {
		if operation != nil {
			operation.cancel()
		}
	}
	for _, operation := range []*serviceOperation{processing, preview} {
		if operation != nil {
			<-operation.done
		}
	}
	return nil
}

// LoadSettings загружает сохранённые настройки или возвращает значения по умолчанию.
func (s *Service) LoadSettings() (config.Settings, error) {
	return config.LoadSettings()
}

// SaveSettings проверяет и сохраняет настройки пользователя.
func (s *Service) SaveSettings(settings config.Settings) error {
	return config.SaveSettings(settings)
}

// SelectFile открывает нативный диалог выбора одного аудиофайла.
func (s *Service) SelectFile() (config.InputInfo, error) {
	path, err := s.choosePath("Выберите аудиофайл", false)
	if err != nil {
		return config.InputInfo{}, err
	}
	if path == "" {
		return config.InputInfo{}, nil
	}
	return s.InspectPath(path)
}

// SelectFolder открывает нативный диалог выбора одной папки.
func (s *Service) SelectFolder() (config.InputInfo, error) {
	path, err := s.choosePath("Выберите папку с аудиокнигой", true)
	if err != nil {
		return config.InputInfo{}, err
	}
	if path == "" {
		return config.InputInfo{}, nil
	}
	return s.InspectPath(path)
}

// InspectPath проверяет выбранный путь и читает длительность первого аудиофайла.
func (s *Service) InspectPath(path string) (config.InputInfo, error) {
	return processor.InspectPath(path)
}

// GeneratePreview создаёт два пятнадцатисекундных отрывка для сравнения.
func (s *Service) GeneratePreview(opts config.ProcessOptions, positionSec float64) (config.PreviewResult, error) {
	if err := opts.Settings.Validate(); err != nil {
		return config.PreviewResult{}, err
	}
	operation, err := s.beginPreview()
	if err != nil {
		return config.PreviewResult{}, err
	}
	defer s.finishPreview(operation)

	result, err := processor.Generate(operation.ctx, opts, positionSec)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return config.PreviewResult{}, fmt.Errorf("предпросмотр отменён")
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return config.PreviewResult{}, fmt.Errorf("превышено время создания предпросмотра")
		}
		return config.PreviewResult{}, err
	}
	return result, nil
}

// StartProcessing запускает обработку в фоновой горутине и немедленно возвращает управление.
func (s *Service) StartProcessing(opts config.ProcessOptions) error {
	if err := opts.Settings.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(opts.InputPath) == "" {
		return fmt.Errorf("путь к входному файлу или каталогу не задан")
	}
	operation, err := s.beginProcessing()
	if err != nil {
		return err
	}

	go func() {
		defer s.finishProcessing(operation)
		// Pipeline публикует событие об ошибке или отмене самостоятельно.
		_ = processor.Run(operation.ctx, opts, s.emitProgress)
	}()
	return nil
}

// CancelProcessing отменяет активную обработку. Повторный вызов безопасен.
func (s *Service) CancelProcessing() error {
	s.mu.Lock()
	operation := s.processing
	s.mu.Unlock()
	if operation != nil {
		operation.cancel()
	}
	return nil
}

// OpenOutputFolder открывает каталог с готовой аудиокнигой средствами операционной системы.
func (s *Service) OpenOutputFolder(path string) error {
	return platform.OpenFolder(path)
}

func (s *Service) choosePath(title string, directory bool) (string, error) {
	app := s.application()
	if app == nil {
		return "", fmt.Errorf("окно приложения ещё не готово")
	}

	dialog := app.Dialog.OpenFile().SetTitle(title)
	if directory {
		dialog.CanChooseDirectories(true).CanChooseFiles(false)
	} else {
		dialog.CanChooseFiles(true).CanChooseDirectories(false).
			AddFilter("Поддерживаемые аудиофайлы", audioFileFilter)
	}
	if window := app.Window.Current(); window != nil {
		dialog.AttachToWindow(window)
	}
	path, err := dialog.PromptForSingleSelection()
	if err != nil {
		return "", fmt.Errorf("не удалось открыть диалог выбора: %w", err)
	}
	return path, nil
}

func (s *Service) application() *application.App {
	if s.app != nil {
		return s.app
	}
	return application.Get()
}

func (s *Service) newOperationLocked() (*serviceOperation, error) {
	if s.stopping {
		return nil, fmt.Errorf("приложение закрывается, поэтому новую задачу запустить нельзя")
	}
	parent := s.appContext
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	return &serviceOperation{
		ctx:    ctx,
		cancel: cancel,
		done:   make(chan struct{}),
	}, nil
}

func (s *Service) beginProcessing() (*serviceOperation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.processing != nil {
		return nil, fmt.Errorf("обработка уже выполняется")
	}
	operation, err := s.newOperationLocked()
	if err != nil {
		return nil, err
	}
	s.processing = operation
	return operation, nil
}

func (s *Service) beginPreview() (*serviceOperation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.preview != nil {
		return nil, fmt.Errorf("предпросмотр уже выполняется")
	}
	operation, err := s.newOperationLocked()
	if err != nil {
		return nil, err
	}
	s.preview = operation
	return operation, nil
}

func (s *Service) finishProcessing(operation *serviceOperation) {
	operation.cancel()
	close(operation.done)
	s.mu.Lock()
	if s.processing == operation {
		s.processing = nil
	}
	s.mu.Unlock()
}

func (s *Service) finishPreview(operation *serviceOperation) {
	operation.cancel()
	close(operation.done)
	s.mu.Lock()
	if s.preview == operation {
		s.preview = nil
	}
	s.mu.Unlock()
}

func (s *Service) emitProgress(event config.ProgressEvent) {
	app := s.application()
	if app == nil {
		return
	}
	app.Event.Emit(progressEventName, event)
}

// handleDroppedFiles обрабатывает первый поддерживаемый путь из перетаскивания.
func (s *Service) handleDroppedFiles(paths []string) {
	var lastErr error
	for _, path := range paths {
		info, err := s.InspectPath(path)
		if err != nil {
			lastErr = err
			continue
		}
		if info.FileCount == 0 {
			continue
		}
		app := s.application()
		if app != nil {
			app.Event.Emit(inputSelectedEventName, info)
		}
		return
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("в выбранном пути не найдено поддерживаемых аудиофайлов")
	}
	app := s.application()
	if app != nil {
		app.Event.Emit(inputErrorEventName, map[string]string{"error": lastErr.Error()})
	}
}
