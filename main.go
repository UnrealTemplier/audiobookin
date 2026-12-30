package main

import (
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func main() {
	app := application.New(application.Options{
		Name: "AudioBookPrep",
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "Аудиобукин",
		Width:          1100,
		Height:         800,
		EnableFileDrop: true,
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
