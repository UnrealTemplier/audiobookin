package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend
var frontendAssets embed.FS

func main() {
	service := &Service{}
	app := application.New(application.Options{
		Name: "AudioBookPrep",
		Services: []application.Service{
			application.NewService(service),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(frontendAssets),
		},
	})
	service.app = app

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "Аудиобукин",
		Width:          1100,
		Height:         800,
		MinWidth:       800,
		MinHeight:      600,
		EnableFileDrop: true,
		URL:            "/",
	})

	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		paths := append([]string(nil), event.Context().DroppedFiles()...)
		if len(paths) == 0 {
			return
		}
		go service.handleDroppedFiles(paths)
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
