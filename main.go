package main

import (
	"embed"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"ideatopress/internal/recent"
	"ideatopress/internal/settings"
	"ideatopress/internal/theme"
)

// AppName is shown in the window title.
const AppName = "Idea to Press"

//go:embed all:frontend/dist
var assets embed.FS

// The window icon on Linux (Windows and macOS take theirs from build/).
//
//go:embed build/linux/icon.png
var linuxIcon []byte

func main() {
	recentFile, err := recent.DefaultFile()
	if err != nil {
		recentFile = filepath.Join(os.TempDir(), "idea-to-press-recent.json")
	}
	settingsFile, err := settings.DefaultFile()
	if err != nil {
		settingsFile = filepath.Join(os.TempDir(), "idea-to-press-settings.json")
	}
	app := NewApp(recentFile, settingsFile)
	absArgs(os.Args[1:])
	app.startFile = bookArg(os.Args[1:])

	// Match the window background to the OS theme so it does not flash
	// the wrong colour before the page loads.
	bg := &options.RGBA{R: 250, G: 248, B: 244, A: 255}
	if app.themeMode() == theme.Dark {
		bg = &options.RGBA{R: 30, G: 30, B: 32, A: 255}
	}

	err = wails.Run(&options.App{
		Title:     AppName,
		Width:     1280,
		Height:    800,
		MinWidth:  800,
		MinHeight: 500,
		AssetServer: &assetserver.Options{
			Assets:  assets,
			Handler: imageHandler{app},
		},
		BackgroundColour:   bg,
		OnStartup:          app.startup,
		OnShutdown:         app.shutdown,
		SingleInstanceLock: app.singleInstance(),
		Bind:               []interface{}{app},
		Menu:               app.buildMenu(),
		Windows:            &windows.Options{Theme: windows.SystemDefault},
		Linux:              &linux.Options{ProgramName: "idea-to-press", Icon: linuxIcon},
		Mac: &mac.Options{
			Appearance: mac.DefaultAppearance,
			OnFileOpen: app.fileOpened, // a book double-clicked in Finder (openfile.go)
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
