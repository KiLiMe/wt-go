package desktop

import (
	"log"
	"os"

	"github.com/vivaui/viva/app"

	"wtgo/internal/cli"
	"wtgo/internal/store"
	"wtgo/internal/sys"
)

func Run() int {
	args := os.Args[1:]
	var command cli.Result
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	} else {
		command = cli.Run(args, os.Stdin, os.Stdout, os.Stderr)
		if command.Handled {
			return command.Code
		}
		args = nil
	}
	if err := run(command.StartDir, args); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

func run(dir string, args []string) error {
	sys.UseBundledConPTY()
	if err := sys.HoldChildren(); err != nil {
		log.Print(err)
	}
	settings := store.Default()
	data, ok, err := sys.ReadSettings()
	if err != nil {
		return err
	}
	var loadErr error
	if ok {
		parsed, err := parseSettings(data)
		if err == nil {
			settings = parsed
		} else {
			loadErr = err
			if _, archiveErr := sys.ArchiveSettings(data); archiveErr != nil {
				log.Print(archiveErr)
			}
		}
	} else {
		// The first launch probes the machine once and writes what it found;
		// after that settings.json is the only source of profiles.
		settings.Profiles = profilesFromFound(discoverFound())
		data, err = store.Marshal(settings)
		if err == nil {
			err = sys.WriteSettings(data)
		}
		if err != nil {
			loadErr = err
		}
	}
	window, err := OpenAt(settings, args, dir)
	if err != nil {
		return err
	}
	defer window.Close()
	window.err = loadErr
	if loadErr == nil {
		window.settingsData = data
	}
	window.watchSettings()
	window.appearanceStop = app.WatchSystemAppearance(window.inv.Invalidate)
	return app.RunApplication(func(application *app.Application) error {
		config := window.Config()
		config.OnClosed = func() {
			window.flushState()
			application.Quit()
		}
		native, err := application.OpenWindow(config, nil)
		if err != nil {
			return err
		}
		window.native = native
		window.CloseWindow = native.Close
		window.syncTitle()
		_ = native.SetAlwaysOnTop(window.settings.AlwaysOnTop)
		return nil
	})
}
