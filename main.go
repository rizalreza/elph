package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"slices"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"elph/internal/session"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// ssh runs SSH_ASKPASS as a separate program, passing the prompt as its only argument, so
	// the app cannot tell from argv alone. The handoff variable is set only in the child ssh's
	// environment: seeing it means this process was started as the helper, before any GUI.
	// `--askpass` on argv does the same for manual smoke tests.
	if session.IsAskpass() || slices.Contains(os.Args[1:], "--askpass") {
		if password, ok := session.ReadPasswordFromOS(); ok {
			fmt.Fprint(os.Stdout, password)
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, "elph askpass: no password available")
		os.Exit(1)
	}

	service, err := NewService()
	if err != nil {
		fmt.Fprintln(os.Stderr, "elph:", err)
		os.Exit(1)
	}
	service.SweepPasswordFiles()

	err = wails.Run(&options.App{
		Title:     "elph",
		Width:     1100,
		Height:    720,
		MinWidth:  760,
		MinHeight: 520,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 24, G: 26, B: 31, A: 1},
		OnStartup: func(ctx context.Context) {
			service.SetContext(ctx)
			service.SetEmitter(func(event string, data ...any) {
				runtime.EventsEmit(ctx, event, data...)
			})
		},
		OnShutdown: func(ctx context.Context) {
			service.CloseAllSessions()
		},
		Bind: []interface{}{
			service,
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err.Error())
	}
}
