// Package gaming finds games, remembers how each should be boosted, and
// measures whether the boost did anything.
package gaming

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"betterplay/internal/config"
)

type Config struct {
	Mode   string   `json:"mode"`   // on, compare, off
	Boosts []string `json:"boosts"` // tweak IDs without a device
	// Since restarts the comparison: earlier runs do not count.
	Since time.Time `json:"since"`
}

// DefaultBoosts leaves out the GPU clock lock, which can lower peak clocks.
var DefaultBoosts = []string{"cpu.governor", "cpu.boost", "cpu.intel_no_turbo", "mem.compaction"}

type Run struct {
	Game    string    `json:"game"`
	Time    time.Time `json:"time"`
	Boosted bool      `json:"boosted"`
	Boosts  []string  `json:"boosts"`
	Seconds float64   `json:"seconds"` // measured time, 0 if frames were not measured
	FPS     float64   `json:"fps"`
	Low1    float64   `json:"low1"`
	Low01   float64   `json:"low01"`
	Note    string    `json:"note,omitempty"`
}

type Game struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Bytes   float64 `json:"bytes"`
	Config  Config  `json:"config"`
	Runs    []Run   `json:"runs"`
	Verdict Verdict `json:"verdict"`
}

func runsFile() string {
	d := os.Getenv("XDG_DATA_HOME")
	if d == "" {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".local/share")
	}
	return filepath.Join(d, "betterplay", "runs.jsonl")
}

func loadConfigs() (map[string]Config, error) {
	m := map[string]Config{}
	return m, config.Load("games.json", &m)
}

func LoadConfig(id string) (Config, error) {
	m, err := loadConfigs()
	if c, ok := m[id]; ok {
		return c, err
	}
	return Config{Mode: "on", Boosts: DefaultBoosts}, err
}

func SaveConfig(id string, c Config) error {
	if !slices.Contains([]string{"on", "compare", "off"}, c.Mode) {
		return errors.New("unknown mode " + c.Mode)
	}
	m, err := loadConfigs()
	if err != nil {
		return err
	}
	m[id] = c
	return config.Save("games.json", m)
}

// ClearRuns deletes the history of every game.
func ClearRuns() error {
	if err := os.Remove(runsFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func AddRun(r Run) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(runsFile()), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(runsFile(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

// Runs returns one game's runs, oldest first. Unreadable lines are skipped.
func Runs(id string) []Run {
	var out []Run
	f, err := os.Open(runsFile())
	if err != nil {
		return nil
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		var r Run
		if json.Unmarshal(sc.Bytes(), &r) == nil && r.Game == id {
			out = append(out, r)
		}
	}
	return out
}

// ShouldBoost decides the next run. Compare mode alternates.
func ShouldBoost(c Config, runs []Run) bool {
	if c.Mode != "compare" {
		return c.Mode == "on"
	}
	return len(runs) == 0 || !runs[len(runs)-1].Boosted
}

// Games lists installed Steam games.
func Games() ([]Game, error) {
	configs, err := loadConfigs()
	if err != nil {
		return nil, err
	}
	home, _ := os.UserHomeDir()
	return steam(filepath.Join(home, ".local/share/Steam"), configs), nil
}

var pair = regexp.MustCompile(`"(\w+)"\s+"([^"]*)"`)

func values(path, key string) []string {
	b, _ := os.ReadFile(path)
	var out []string
	for _, m := range pair.FindAllStringSubmatch(string(b), -1) {
		if m[1] == key {
			out = append(out, m[2])
		}
	}
	return out
}

func steam(root string, configs map[string]Config) []Game {
	var out []Game
	for _, lib := range values(root+"/steamapps/libraryfolders.vdf", "path") {
		files, _ := filepath.Glob(lib + "/steamapps/appmanifest_*.acf")
		for _, f := range files {
			id, name := values(f, "appid"), values(f, "name")
			if len(id) == 0 || len(name) == 0 || strings.HasPrefix(name[0], "Steam Linux Runtime") ||
				strings.HasPrefix(name[0], "Proton ") || strings.HasPrefix(name[0], "Steamworks Common") {
				continue
			}
			g := Game{ID: id[0], Name: name[0], Config: Config{Mode: "on", Boosts: DefaultBoosts}, Runs: Runs(id[0])}
			if s := values(f, "SizeOnDisk"); len(s) > 0 {
				g.Bytes, _ = strconv.ParseFloat(s[0], 64)
			}
			if c, ok := configs[g.ID]; ok {
				g.Config = c
			}
			g.Verdict = Compare(g.Runs, g.Config)
			out = append(out, g)
		}
	}
	slices.SortFunc(out, func(a, b Game) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// ParseLog reads a MangoHud frame log: two system lines, a header, one line per frame.
func ParseLog(r io.Reader) ([]float64, error) {
	sc := bufio.NewScanner(r)
	col := -1
	var ms []float64
	for sc.Scan() {
		f := strings.Split(sc.Text(), ",")
		if col < 0 {
			col = slices.Index(f, "fps")
			continue
		}
		if col >= len(f) {
			continue // cut off when the game was killed
		}
		// fps is 1000/frametime for that frame, and unlike the frametime
		// column its unit is the same in every MangoHud version.
		if fps, err := strconv.ParseFloat(f[col], 64); err == nil && fps > 0 {
			ms = append(ms, 1000/fps)
		}
	}
	if col < 0 {
		return nil, errors.New("not a MangoHud frame log")
	}
	return ms, sc.Err()
}

// Measure fills in the frame statistics. A low is the frame rate of the
// slowest 1% or 0.1% of frames, averaged by time.
func (r *Run) Measure(ms []float64) {
	if len(ms) == 0 {
		return
	}
	s := slices.Clone(ms)
	slices.SortFunc(s, func(a, b float64) int { return int(b*1e6) - int(a*1e6) })
	rate := func(n int) float64 {
		n = max(1, n)
		sum := 0.0
		for _, v := range s[:n] {
			sum += v
		}
		return 1000 * float64(n) / sum
	}
	r.FPS, r.Low1, r.Low01 = rate(len(s)), rate(len(s)/100), rate(len(s)/1000)
	r.Seconds = float64(len(s)) / r.FPS
}

// EnoughRuns per side: if a boost does nothing, the two sides separate
// completely by luck in 2 of C(8,4) = 70 cases, about 3%.
const EnoughRuns = 4

// MinSeconds of frames for a run to count.
const MinSeconds = 60

type Metric struct {
	With    float64 `json:"with"` // medians
	Without float64 `json:"without"`
	Result  string  `json:"result"` // better, worse, unclear
}

type Verdict struct {
	With    int    `json:"with"` // runs counted
	Without int    `json:"without"`
	Needed  int    `json:"needed"`
	FPS     Metric `json:"fps"`
	Low1    Metric `json:"low1"`
}

// Compare uses the first runs since the comparison started: boosted ones made
// with the current set of boosts, and unboosted ones.
func Compare(runs []Run, c Config) Verdict {
	v := Verdict{Needed: EnoughRuns}
	want := slices.Sorted(slices.Values(c.Boosts))
	var with, without []Run
	for _, r := range runs {
		if r.Seconds < MinSeconds || r.Time.Before(c.Since) {
			continue
		}
		if !r.Boosted {
			without = append(without, r)
		} else if slices.Equal(slices.Sorted(slices.Values(r.Boosts)), want) {
			with = append(with, r)
		}
	}
	// Equal, capped sides: the 3% above only holds for a fixed number of runs.
	with, without = with[:min(len(with), EnoughRuns)], without[:min(len(without), EnoughRuns)]
	v.With, v.Without = len(with), len(without)
	v.FPS = metric(with, without, func(r Run) float64 { return r.FPS })
	v.Low1 = metric(with, without, func(r Run) float64 { return r.Low1 })
	return v
}

func metric(with, without []Run, get func(Run) float64) Metric {
	pick := func(runs []Run) []float64 {
		var out []float64
		for _, r := range runs {
			out = append(out, get(r))
		}
		slices.Sort(out)
		return out
	}
	a, b := pick(with), pick(without)
	m := Metric{Result: "unclear"}
	if len(a) > 0 {
		m.With = (a[(len(a)-1)/2] + a[len(a)/2]) / 2
	}
	if len(b) > 0 {
		m.Without = (b[(len(b)-1)/2] + b[len(b)/2]) / 2
	}
	if len(a) >= EnoughRuns && len(b) >= EnoughRuns {
		if a[0] > b[len(b)-1] {
			m.Result = "better"
		} else if a[len(a)-1] < b[0] {
			m.Result = "worse"
		}
	}
	return m
}
