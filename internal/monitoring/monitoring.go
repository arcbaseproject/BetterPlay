// Package monitoring samples live counters. Nothing runs between samples:
// the window asks for one while it is visible.
package monitoring

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Sensor struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
}

type Core struct {
	ID   int     `json:"id"`
	Busy float64 `json:"busy"` // percent
	MHz  float64 `json:"mhz"`
}

type GPU struct {
	Name      string  `json:"name"`
	Busy      float64 `json:"busy"`
	VRAMUsed  float64 `json:"vramUsed"`
	VRAMTotal float64 `json:"vramTotal"`
	MHz       float64 `json:"mhz"`
	Watts     float64 `json:"watts"`
	Temp      float64 `json:"temp"`
}

type Sample struct {
	CPU      float64            `json:"cpu"`
	Cores    []Core             `json:"cores"`
	MemUsed  float64            `json:"memUsed"` // bytes
	MemTotal float64            `json:"memTotal"`
	SwapUsed float64            `json:"swapUsed"`
	Rates    map[string]float64 `json:"rates"`    // per second
	Pressure map[string]float64 `json:"pressure"` // percent of time stalled, 10 s average
	Temps    []Sensor           `json:"temps"`
	GPUs     []GPU              `json:"gpus"`
}

type Monitor struct {
	mu   sync.Mutex
	at   time.Time
	cpu  []ticks
	ctrs map[string]float64
}

// Sample reports rates since the previous call; the first call has none.
func (m *Monitor) Sample() Sample {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Sample{Rates: map[string]float64{}, Pressure: map[string]float64{}}

	now, stat := time.Now(), read("/proc/stat")
	cpu, ctrs := cpuTimes(stat), counters(stat)
	for i, t := range cpu {
		busy := 0.0
		if i < len(m.cpu) && t.id == m.cpu[i].id && t.total > m.cpu[i].total {
			busy = 100 * (t.busy - m.cpu[i].busy) / (t.total - m.cpu[i].total)
		}
		if i == 0 {
			s.CPU = busy
			continue
		}
		mhz := number("/sys/devices/system/cpu/cpu"+strconv.Itoa(t.id)+"/cpufreq/scaling_cur_freq") / 1000
		s.Cores = append(s.Cores, Core{t.id, busy, mhz})
	}
	if secs := now.Sub(m.at).Seconds(); m.ctrs != nil && secs > 0 {
		for k, v := range ctrs {
			if old, ok := m.ctrs[k]; ok { // a device plugged in just now has no rate yet
				s.Rates[k] = max(0, v-old) / secs
			}
		}
	}
	m.at, m.cpu, m.ctrs = now, cpu, ctrs

	mem := map[string]float64{}
	for _, l := range strings.Split(read("/proc/meminfo"), "\n") {
		if f := strings.Fields(l); len(f) > 1 {
			mem[f[0]] = parse(f[1]) * 1024
		}
	}
	s.MemTotal, s.MemUsed = mem["MemTotal:"], mem["MemTotal:"]-mem["MemAvailable:"]
	s.SwapUsed = mem["SwapTotal:"] - mem["SwapFree:"]

	for _, r := range []string{"cpu", "memory", "io"} {
		if _, after, ok := strings.Cut(read("/proc/pressure/"+r), "some avg10="); ok {
			s.Pressure[r] = parse(strings.Fields(after)[0])
		}
	}
	s.Temps, s.GPUs = temps(), gpus()
	return s
}

type ticks struct {
	id          int // meaningless for the first entry, which is all CPUs together
	busy, total float64
}

func cpuTimes(stat string) []ticks {
	var out []ticks
	for _, l := range strings.Split(stat, "\n") {
		f := strings.Fields(l)
		if len(f) < 9 || !strings.HasPrefix(f[0], "cpu") {
			continue
		}
		total := 0.0
		for _, v := range f[1:9] { // guest time is already part of user time
			total += parse(v)
		}
		id, _ := strconv.Atoi(f[0][3:])
		out = append(out, ticks{id, total - parse(f[4]) - parse(f[5]), total})
	}
	return out
}

var wholeDisk = regexp.MustCompile(`^(nvme\d+n\d+|sd[a-z]+|vd[a-z]+|mmcblk\d+)$`)

func counters(stat string) map[string]float64 {
	c := map[string]float64{}
	for _, l := range strings.Split(stat, "\n") {
		if f := strings.Fields(l); len(f) > 1 && (f[0] == "ctxt" || f[0] == "intr" || f[0] == "softirq") {
			c[f[0]] = parse(f[1])
		}
	}
	for _, l := range strings.Split(read("/proc/vmstat"), "\n") {
		if f := strings.Fields(l); len(f) == 2 && (f[0] == "pgfault" || f[0] == "pgmajfault") {
			c[f[0]] = parse(f[1])
		}
	}
	for _, l := range strings.Split(read("/proc/diskstats"), "\n") {
		if f := strings.Fields(l); len(f) > 10 && wholeDisk.MatchString(f[2]) {
			c["read:"+f[2]] = parse(f[5]) * 512
			c["write:"+f[2]] = parse(f[9]) * 512
		}
	}
	nics, _ := filepath.Glob("/sys/class/net/*/device") // physical adapters only
	for _, n := range nics {
		c["down:"+filepath.Base(filepath.Dir(n))] = number(filepath.Dir(n) + "/statistics/rx_bytes")
		c["up:"+filepath.Base(filepath.Dir(n))] = number(filepath.Dir(n) + "/statistics/tx_bytes")
	}
	return c
}

func temps() []Sensor {
	var out []Sensor
	files, _ := filepath.Glob("/sys/class/hwmon/hwmon*/temp*_input")
	for _, f := range files {
		v := number(f)
		if v <= 0 {
			continue
		}
		name := read(filepath.Dir(f) + "/name")
		if l := read(strings.TrimSuffix(f, "_input") + "_label"); l != "" {
			name += " " + l
		}
		out = append(out, Sensor{name, v / 1000})
	}
	return out
}

// shortcut: usage counters exist for amdgpu only; add NVML and i915 PMU when there is hardware to test on.
func gpus() []GPU {
	var out []GPU
	files, _ := filepath.Glob("/sys/class/drm/card*/device/gpu_busy_percent")
	for _, f := range files {
		d := filepath.Dir(f)
		card := filepath.Base(filepath.Dir(d))
		if strings.Contains(card, "-") {
			continue
		}
		g := GPU{Name: card, Busy: number(f), VRAMUsed: number(d + "/mem_info_vram_used"), VRAMTotal: number(d + "/mem_info_vram_total")}
		if h, _ := filepath.Glob(d + "/hwmon/hwmon*"); len(h) > 0 {
			g.MHz = number(h[0]+"/freq1_input") / 1e6
			g.Temp = number(h[0]+"/temp1_input") / 1000
			g.Watts = max(number(h[0]+"/power1_average"), number(h[0]+"/power1_input")) / 1e6
		}
		out = append(out, g)
	}
	return out
}

func read(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

func parse(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

func number(path string) float64 { return parse(read(path)) }
