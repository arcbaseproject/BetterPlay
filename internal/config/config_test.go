package config

import (
	"os"
	"testing"
)

func TestSettingsRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if s, err := LoadSettings(); err != nil || s != Defaults() {
		t.Fatalf("first start: %+v, %v", s, err)
	}
	want := Settings{Theme: "dark", TextSize: 18, StartPage: "games", Level: "expert", Narrow: true, Interval: 5, Fahrenheit: true, Persist: true}
	if err := Save("settings.json", want); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadSettings(); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestOldAndBrokenFiles(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := Save("settings.json", map[string]any{"theme": "dark", "textSize": 900, "interval": 0}); err != nil {
		t.Fatal(err)
	}
	if s, err := LoadSettings(); err != nil || s.TextSize != 20 || s.Interval != 1 || !s.Animations {
		t.Errorf("got %+v, %v", s, err)
	}
	os.WriteFile(path("settings.json"), []byte("{"), 0o644)
	if s, err := LoadSettings(); err == nil || s != Defaults() {
		t.Errorf("broken file: %+v, %v", s, err)
	}
}
