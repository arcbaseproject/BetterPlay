package gaming

import (
	"math"
	"os"
	"strings"
	"testing"
)

func TestMeasureWeighsByTime(t *testing.T) {
	ms := make([]float64, 200)
	for i := range ms {
		ms[i] = 10
	}
	ms[7], ms[90] = 100, 50
	var r Run
	r.Measure(ms)
	if math.Abs(r.FPS-200/2.13) > 0.01 || math.Abs(r.Low1-1000/75.0) > 0.01 || r.Low01 != 10 || math.Abs(r.Seconds-2.13) > 0.001 {
		t.Errorf("got %+v", r)
	}
}

func TestParseLogSurvivesCutOffLine(t *testing.T) {
	got, err := ParseLog(strings.NewReader("os,cpu\nArch,Ryzen\nfps,frametime,cpu_load\n100,10,5\n50,20,5\n0,0,0\n2"))
	if err != nil || len(got) != 3 || got[0] != 10 || got[1] != 20 {
		t.Errorf("got %v, %v", got, err)
	}
	if _, err := ParseLog(strings.NewReader("hello\n")); err == nil {
		t.Error("accepted a file that is not a log")
	}
}

func runs(boosted bool, fps ...float64) []Run {
	var out []Run
	for _, f := range fps {
		r := Run{Boosted: boosted, Seconds: 300, FPS: f, Low1: 50}
		if boosted {
			r.Boosts = []string{"b", "a"}
		}
		out = append(out, r)
	}
	return out
}

func TestCompare(t *testing.T) {
	boosts := Config{Boosts: []string{"a", "b"}}
	for _, c := range []struct {
		name          string
		with, without []float64
		want          string
	}{
		{"clear gain", []float64{110, 112, 111, 115}, []float64{100, 101, 99, 105}, "better"},
		{"clear loss", []float64{90, 91, 89, 92}, []float64{100, 101, 99, 105}, "worse"},
		{"overlap", []float64{110, 112, 104, 115}, []float64{100, 101, 99, 105}, "unclear"},
		{"too few runs", []float64{200, 200, 200}, []float64{100, 100, 100, 100}, "unclear"},
	} {
		v := Compare(append(runs(true, c.with...), runs(false, c.without...)...), boosts)
		if v.FPS.Result != c.want {
			t.Errorf("%s: got %s", c.name, v.FPS.Result)
		}
		if v.Low1.Result != "unclear" {
			t.Errorf("%s: equal lows gave %s", c.name, v.Low1.Result)
		}
	}
	if v := Compare(runs(true, 1, 2, 3, 4), Config{Boosts: []string{"a"}}); v.With != 0 {
		t.Error("counted runs made with other boosts")
	}
}

func TestCompareModeAlternates(t *testing.T) {
	c := Config{Mode: "compare"}
	if !ShouldBoost(c, nil) || ShouldBoost(c, runs(true, 1)) || !ShouldBoost(c, runs(false, 1)) {
		t.Error("does not alternate")
	}
}

func TestSteamSkipsTools(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	root := t.TempDir()
	os.MkdirAll(root+"/steamapps", 0o755)
	for name, body := range map[string]string{
		"libraryfolders.vdf": `"0" { "path" "` + root + `" }`,
		"appmanifest_10.acf": `"appid" "10" "name" "Some Game" "SizeOnDisk" "5"`,
		"appmanifest_20.acf": `"appid" "20" "name" "Proton 10.0"`,
		"appmanifest_30.acf": `"appid" "30" "name" "Steam Linux Runtime 3.0 (sniper)"`,
	} {
		os.WriteFile(root+"/steamapps/"+name, []byte(body), 0o644)
	}
	got := steam(root, map[string]Config{"10": {Mode: "off"}})
	if len(got) != 1 || got[0].Name != "Some Game" || got[0].Bytes != 5 || got[0].Config.Mode != "off" {
		t.Errorf("got %+v", got)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if err := SaveConfig("10", Config{Mode: "compare", Boosts: []string{"cpu.governor"}}); err != nil {
		t.Fatal(err)
	}
	if c, err := LoadConfig("10"); err != nil || c.Mode != "compare" || len(c.Boosts) != 1 {
		t.Errorf("got %+v, %v", c, err)
	}
	if SaveConfig("10", Config{Mode: "max"}) == nil {
		t.Error("accepted an unknown mode")
	}
}
