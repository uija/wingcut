package main

import (
	"log"
	"os"
	"path/filepath"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/uija/wingcut/internal/config"
	"github.com/uija/wingcut/internal/i18n"
	"github.com/uija/wingcut/internal/view"
)

const (
	minWidth      = 1000
	minHeight     = 600
	defaultWidth  = 1280
	defaultHeight = 800
)

func main() {
	logfile := openLogfile()

	cfg, err := config.Load()
	if err != nil {
		log.Printf("Unable to load config. %v", err)
	}
	if err := i18n.SetLanguage(cfg.Language); err != nil {
		log.Printf("Unable to set language. %v", err)
	}

	go func() {
		window := new(app.Window)
		width := defaultWidth
		height := defaultHeight
		if cfg.WindowWidth > 0 && cfg.WindowHeight > 0 {
			width = max(minWidth, cfg.WindowWidth)
			height = max(minHeight, cfg.WindowHeight)
		}
		window.Option(
			app.Title("WingCut"),
			app.Size(unit.Dp(width), unit.Dp(height)),
			app.MinSize(unit.Dp(minWidth), unit.Dp(minHeight)),
		)
		if err := run(cfg, window); err != nil {
			log.Print(err)
		}
		if logfile != nil {
			logfile.Close()
		}
		os.Exit(0)
	}()
	app.Main()
}

// openLogfile redirects the log into the config directory unless
// WINGCUT_MODE=development is set.
func openLogfile() *os.File {
	if os.Getenv("WINGCUT_MODE") == "development" {
		return nil
	}
	dir, err := config.Dir()
	if err != nil {
		log.Printf("Unable to create config dir. %v", err)
		return nil
	}
	logfile, err := os.OpenFile(filepath.Join(dir, "wingcut.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		log.Printf("Unable to create logfile. %v", err)
		return nil
	}
	log.SetOutput(logfile)
	return logfile
}

func run(cfg *config.Config, window *app.Window) error {
	shell := view.NewShell(cfg, func() {
		window.Perform(system.ActionClose)
	}, window.Invalidate)

	var ops op.Ops
	var lastWidth, lastHeight int
	for {
		switch event := window.Event().(type) {
		case app.DestroyEvent:
			if lastWidth > 0 && lastHeight > 0 {
				cfg.WindowWidth = lastWidth
				cfg.WindowHeight = lastHeight
				if err := cfg.Save(); err != nil {
					log.Printf("Unable to save config. %v", err)
				}
			}
			return event.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, event)
			lastWidth = int(gtx.Metric.PxToDp(gtx.Constraints.Max.X))
			lastHeight = int(gtx.Metric.PxToDp(gtx.Constraints.Max.Y))
			shell.Layout(gtx)
			event.Frame(gtx.Ops)
		}
	}
}
