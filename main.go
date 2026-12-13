package main

import (
	"embed"
	"log"

	"betterplay/internal/optimization"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	err := wails.Run(&options.App{
		Title: "BetterPlay", Width: 1100, Height: 760, MinWidth: 640, MinHeight: 480,
		AssetServer: &assetserver.Options{Assets: assets},
		Bind:        []any{&App{engine: optimization.System()}},
	})
	if err != nil {
		log.Fatal(err)
	}
}
