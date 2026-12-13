package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"betterplay/internal/config"
	"betterplay/internal/gaming"
	"betterplay/internal/hardware"
	"betterplay/internal/monitoring"
	"betterplay/internal/optimization"
)

// Only the root-owned installed helper is ever elevated. Running one from the
// build folder as root would let any program of this user replace it first.
const helperPath = "/usr/lib/betterplay/betterplay-helper"

// App is the API the window calls.
type App struct {
	monitor monitoring.Monitor
	engine  *optimization.Engine
}

func (a *App) Hardware() []hardware.Group               { return hardware.Detect() }
func (a *App) Sample() monitoring.Sample                { return a.monitor.Sample() }
func (a *App) Overview() (optimization.Overview, error) { return a.engine.Overview() }
func (a *App) HelperInstalled() bool                    { _, err := os.Stat(helperPath); return err == nil }
func (a *App) Preview(c []optimization.Change) ([]optimization.Write, error) {
	return a.engine.Preview(c)
}

func (a *App) Games() ([]gaming.Game, error)             { return gaming.Games() }
func (a *App) SaveGame(id string, c gaming.Config) error { return gaming.SaveConfig(id, c) }

func (a *App) ClearRuns() error { return gaming.ClearRuns() }

func (a *App) Settings() (config.Settings, error)   { return config.LoadSettings() }
func (a *App) SaveSettings(s config.Settings) error { return config.Save("settings.json", s) }
func (a *App) DefaultSettings() config.Settings     { return config.Defaults() }

// HelperOutdated compares the installed helper with one built next to this
// program. An installed copy of the app has none beside it and was updated together.
func (a *App) HelperOutdated() bool {
	self, err := os.Executable()
	if err != nil {
		return false
	}
	built, err := os.ReadFile(filepath.Join(filepath.Dir(self), "betterplay-helper"))
	if err != nil {
		return false
	}
	installed, err := os.ReadFile(helperPath)
	return err == nil && !bytes.Equal(built, installed)
}

// CanMeasure reports whether MangoHud is there to record frames.
func (a *App) CanMeasure() bool { _, err := exec.LookPath("mangohud"); return err == nil }

func (a *App) Apply(changes []optimization.Change, persist bool) error {
	return elevate(map[string]any{"op": "apply", "changes": changes, "persist": persist})
}

// Restore with no IDs restores everything.
func (a *App) Restore(ids []string) error {
	return elevate(map[string]any{"op": "restore", "ids": ids})
}

func elevate(request any) error {
	body, err := json.Marshal(request)
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd := exec.Command("pkexec", helperPath)
	cmd.Stdin, cmd.Stderr = bytes.NewReader(body), &stderr
	err = cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		msg := strings.TrimSpace(stderr.String())
		switch exit.ExitCode() {
		case 126:
			return errors.New("Permission was not given. Nothing was changed.")
		case 127:
			return fmt.Errorf("Could not ask for permission. Start a polkit agent for your desktop, or start BetterPlay from a terminal. Nothing was changed. (%s)", msg)
		}
		return errors.New(msg)
	}
	return err
}
