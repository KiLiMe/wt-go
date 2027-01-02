package desktop

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/vivaui/viva/app"

	"vivaterm/internal/cli"
	"vivaterm/internal/fault"
	"vivaterm/internal/store"
	"vivaterm/internal/sys"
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
	// A window started from Explorer has no console: what it says goes to
	// vivaterm.log too, so that vivaterm diag can read it back later. Viva
	// diagnostics are installed only after that file is open; without it they
	// stay silent instead of writing to a stderr nobody can see.
	cleanupLog := startDesktopLog(sys.OpenLog)
	defer cleanupLog()
	// Started after the log is ready so a listen failure lands in vivaterm.log.
	// Only the window process reaches this point; CLI commands returned above.
	stopProfile := startProfileFromEnv()
	defer stopProfile()
	defer func() {
		if r := recover(); r != nil {
			reportCrash(r)
			panic(r)
		}
	}()
	if err := run(command.StartDir, args); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}

// startDesktopLog redirects the standard logger to vivaterm.log and installs
// the Viva diagnostics handler once that redirection succeeded. OpenLog
// failure leaves both untouched and returns a no-op cleanup.
func startDesktopLog(openLog func() (*os.File, error)) func() {
	f, ferr := openLog()
	if ferr != nil {
		return func() {}
	}
	old := log.Writer()
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	cleanupDiagnostics, _ := installVivaDiagnostics(nil)
	var once sync.Once
	return func() {
		once.Do(func() {
			cleanupDiagnostics()
			log.SetOutput(old)
			_ = f.Close()
		})
	}
}

// faultCode is the code a settings error answers for: a field out of range
// is a different fix from a file that is not JSON at all.
func faultCode(err error) fault.Code {
	if strings.Contains(err.Error(), " must be ") {
		return fault.BadField
	}
	return fault.BadSettings
}

// reportCrash writes what stopped the program next to the settings, so that a
// window that goes away leaves something to read.
func reportCrash(r any) {
	path, err := sys.WriteCrashLog(fmt.Sprint(r), debug.Stack())
	if err != nil {
		log.Printf("vivaterm: %s", fault.Line(fault.Crashed, fmt.Sprintf("%v (%v)", r, err)))
		return
	}
	log.Printf("vivaterm: %s", fault.Line(fault.Crashed, fmt.Sprintf("%v (written to %s)", r, path)))
}

// loadStartupSettings reads settings.json for the window, writing the first
// launch's probed profiles. A file that cannot be read or parsed is reported
// rather than returned as a fatal error: the window still opens with the
// defaults and the fault on screen.
func loadStartupSettings() (settings store.Settings, data, badData []byte, loadErr error) {
	settings = store.Default()
	raw, ok, err := sys.ReadSettings()
	switch {
	case err != nil:
		line := fault.Line(fault.BadSettings, err.Error())
		log.Printf("vivaterm: %s", line)
		return settings, nil, nil, errors.New(line)
	case ok:
		parsed, perr := parseSettings(raw)
		if perr == nil {
			return parsed, raw, nil, nil
		}
		code := faultCode(perr)
		detail := perr.Error()
		badData = raw
		if path, aerr := sys.ArchiveSettings(raw); aerr != nil {
			log.Print(aerr)
		} else if path != "" {
			detail += "; kept at " + path
		}
		line := fault.Line(code, detail)
		log.Printf("vivaterm: %s", line)
		return settings, nil, badData, errors.New(line)
	default:
		// The first launch probes the machine once and writes what it found;
		// after that settings.json is the only source of profiles.
		settings.Profiles = profilesFromFound(discoverFound())
		raw, err = store.Marshal(settings)
		if err == nil {
			err = sys.WriteSettings(raw)
		}
		if err != nil {
			line := fault.Line(fault.SettingsWrite, err.Error())
			log.Printf("vivaterm: %s", line)
			return settings, nil, nil, errors.New(line)
		}
		return settings, raw, nil, nil
	}
}

// openStartupWindow reads the settings, opens the first tab, and opens the
// settings tab when the file was bad so the defaults can be saved over it.
// It is separate from run so the startup states can be exercised without the
// event loop.
func openStartupWindow(dir string, args []string) (*Window, error) {
	settings, data, badData, loadErr := loadStartupSettings()
	// Viva checks VIVA_SOFTWARE_RENDERING when it creates the window, so the
	// setting has to reach the environment before OpenAt/OpenWindow.
	applyGPUAcceleration(settings)
	window, err := OpenAt(settings, args, dir)
	if err != nil {
		return nil, err
	}
	if data != nil {
		window.settingsData = data
	}
	window.badData = badData
	if loadErr != nil {
		// Keep the settings fault apart from a transient startup error such as
		// E301: the settings page opens on the bad file, as the legacy window
		// did, and its note carries E201 even when the bottom bar shows E301.
		window.setSettingsError(loadErr)
		window.preferences()
	}
	return window, nil
}

func run(dir string, args []string) error {
	sys.UseBundledConPTY()
	if err := sys.HoldChildren(); err != nil {
		log.Print(err)
	}
	window, err := openStartupWindow(dir, args)
	if err != nil {
		return err
	}
	defer window.Close()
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
		window.MinimizeWindow = native.Minimize
		if runtime.GOOS == "darwin" {
			window.enableMenuBar(application.SetMenuBar)
		}
		window.syncTitle()
		window.restoreFullscreen(native.SetFullscreen)
		_ = native.SetAlwaysOnTop(window.settings.AlwaysOnTop)
		return nil
	})
}
