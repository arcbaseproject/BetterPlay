// Package config stores the user's own files in ~/.config/betterplay.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Settings of the window. The zero value is never used; see Defaults.
type Settings struct {
	Theme      string `json:"theme"`      // system, light, dark
	TextSize   int    `json:"textSize"`   // pixels
	Animations bool   `json:"animations"` // false also when the system asks for reduced motion
	StartPage  string `json:"startPage"`  // pc, optimizations, games
	Level      string `json:"level"`      // basic, advanced, expert
	Narrow     bool   `json:"narrow"`     // collapsed sidebar
	Interval   int    `json:"interval"`   // seconds between live readings
	Fahrenheit bool   `json:"fahrenheit"`
	Persist    bool   `json:"persist"` // preselect "Keep after reboot"
}

func Defaults() Settings {
	return Settings{Theme: "system", TextSize: 14, Animations: true, StartPage: "pc", Level: "basic", Interval: 1}
}

func LoadSettings() (Settings, error) {
	s := Defaults()
	if err := Load("settings.json", &s); err != nil {
		return Defaults(), err
	}
	// A hand-edited file must not make the window unusable.
	s.TextSize = min(max(s.TextSize, 12), 20)
	s.Interval = min(max(s.Interval, 1), 10)
	return s, nil
}

func path(name string) string {
	d := os.Getenv("XDG_CONFIG_HOME")
	if d == "" {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".config")
	}
	return filepath.Join(d, "betterplay", name)
}

// Load leaves v as it is when the file does not exist.
func Load(name string, v any) error {
	b, err := os.ReadFile(path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func Save(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path(name)), 0o755); err != nil {
		return err
	}
	tmp := path(name) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path(name))
}
