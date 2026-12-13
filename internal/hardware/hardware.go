// Package hardware describes the machine from /sys and /proc.
package hardware

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type Fact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Group is one part of the machine.
type Group struct {
	Kind   string `json:"kind"`   // picks the icon and live values
	Device string `json:"device"` // kernel name, when there can be several
	Title  string `json:"title"`
	Brief  string `json:"brief"`
	Facts  []Fact `json:"facts"`
	// Threads by core by shared last-level cache, for processors only.
	Dies [][][]int `json:"dies"`
}

func (g *Group) add(name, value string) {
	if value = strings.TrimSpace(value); value != "" {
		g.Facts = append(g.Facts, Fact{name, value})
	}
}

// Detect leaves out anything the kernel does not report.
func Detect() []Group {
	var out []Group
	for _, g := range append([]Group{system(), cpu(), memory()}, slices.Concat(gpus(), disks(), networks(), []Group{monitors(), audio()})...) {
		if len(g.Facts) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func system() Group {
	g := Group{Kind: "system", Title: read("/sys/class/dmi/id/board_name")}
	if g.Title == "" {
		g.Title = "System"
	}
	g.add("Distribution", keyValues("/etc/os-release", "=")["PRETTY_NAME"])
	g.add("Kernel", read("/proc/sys/kernel/osrelease"))
	g.Brief = strings.TrimSpace(keyValues("/etc/os-release", "=")["PRETTY_NAME"] + ", kernel " + read("/proc/sys/kernel/osrelease"))
	g.add("Init", read("/proc/1/comm"))
	g.add("Session", strings.TrimSpace(os.Getenv("XDG_CURRENT_DESKTOP")+" "+os.Getenv("XDG_SESSION_TYPE")))
	g.add("Motherboard", read("/sys/class/dmi/id/board_vendor")+" "+read("/sys/class/dmi/id/board_name"))
	g.add("Firmware", read("/sys/class/dmi/id/bios_version")+" "+read("/sys/class/dmi/id/bios_date"))
	if slices.Contains(strings.Fields(keyValues("/proc/cpuinfo", ":")["flags"]), "hypervisor") {
		g.add("Virtual machine", "yes, "+read("/sys/class/dmi/id/sys_vendor"))
	}
	return g
}

func cpu() Group {
	info := keyValues("/proc/cpuinfo", ":")
	name, _, _ := strings.Cut(info["model name"], " with ")
	g := Group{Kind: "cpu", Title: name}
	if name == "" {
		g.Title = "Processor"
	}
	g.add("Model", info["model name"])
	threads := glob("/sys/devices/system/cpu/cpu[0-9]*/topology")
	cores := map[string]bool{}
	for _, t := range threads {
		cores[read(t+"/physical_package_id")+":"+read(t+"/core_id")] = true
	}
	g.Brief = fmt.Sprintf("%d cores, %d threads", len(cores), len(threads))
	g.add("Cores", g.Brief)
	g.Dies = topology("/sys/devices/system/cpu")
	if p := read("/sys/devices/cpu_core/cpus"); p != "" {
		g.add("Performance cores", "CPUs "+p)
		g.add("Efficiency cores", "CPUs "+read("/sys/devices/cpu_atom/cpus"))
	}
	for _, c := range glob("/sys/devices/system/cpu/cpu0/cache/index*") {
		g.add("L"+read(c+"/level")+" "+strings.ToLower(read(c+"/type")), read(c+"/size")+", shared by CPUs "+read(c+"/shared_cpu_list"))
	}
	g.add("NUMA nodes", strconv.Itoa(len(glob("/sys/devices/system/node/node[0-9]*"))))
	g.add("Frequency driver", read("/sys/devices/system/cpu/cpufreq/policy0/scaling_driver"))
	if khz, err := strconv.Atoi(read("/sys/devices/system/cpu/cpufreq/policy0/cpuinfo_max_freq")); err == nil {
		g.add("Maximum frequency", fmt.Sprintf("%.2f GHz", float64(khz)/1e6))
	}
	var sets []string
	for _, f := range strings.Fields(info["flags"]) {
		if slices.Contains([]string{"sse4_2", "avx", "avx2", "avx512f", "fma", "aes", "sha_ni", "vaes"}, f) {
			sets = append(sets, f)
		}
	}
	g.add("Instruction sets", strings.Join(sets, ", "))
	return g
}

func topology(dir string) [][][]int {
	var out [][][]int
	die, core := map[string]int{}, map[string][2]int{}
	for i := range glob(dir + "/cpu[0-9]*") {
		cpu := dir + "/cpu" + strconv.Itoa(i)
		siblings := read(cpu + "/topology/thread_siblings_list")
		if siblings == "" {
			continue // offline
		}
		if at, ok := core[siblings]; ok {
			out[at[0]][at[1]] = append(out[at[0]][at[1]], i)
			continue
		}
		cache := read(cpu + "/cache/index3/shared_cpu_list")
		d, ok := die[cache]
		if !ok {
			d = len(out)
			die[cache] = d
			out = append(out, nil)
		}
		core[siblings] = [2]int{d, len(out[d])}
		out[d] = append(out[d], []int{i})
	}
	return out
}

func memory() Group {
	g := Group{Kind: "memory", Title: "Memory"}
	if kb, err := strconv.ParseFloat(strings.TrimSuffix(keyValues("/proc/meminfo", ":")["MemTotal"], " kB"), 64); err == nil {
		g.Brief = fmt.Sprintf("%.1f GiB usable", kb/(1<<20))
		g.add("Usable", fmt.Sprintf("%.1f GiB", kb/(1<<20)))
	}
	for _, l := range lines("/proc/swaps")[1:] {
		f := strings.Fields(l)
		if kb, err := strconv.ParseFloat(f[2], 64); err == nil {
			g.add("Swap", fmt.Sprintf("%s, %.1f GiB", f[0], kb/(1<<20)))
		}
	}
	return g
}

func gpus() []Group {
	var out []Group
	for _, c := range glob("/sys/class/drm/card[0-9]*/device/vendor") {
		d := filepath.Dir(c)
		card := filepath.Base(filepath.Dir(d))
		if strings.Contains(card, "-") {
			continue // connector, not a card
		}
		g := Group{Kind: "gpu", Device: card, Title: pciName(read(d+"/vendor"), read(d+"/device"))}
		g.add("Kernel name", card)
		g.add("Driver", link(d+"/driver"))
		if b, err := strconv.ParseFloat(read(d+"/mem_info_vram_total"), 64); err == nil {
			g.Brief = fmt.Sprintf("%.0f GiB video memory", b/(1<<30))
			g.add("Video memory", fmt.Sprintf("%.1f GiB", b/(1<<30)))
		}
		g.add("PCIe link", strings.Trim(read(d+"/current_link_speed")+" x"+read(d+"/current_link_width"), " x"))
		out = append(out, g)
	}
	var icds []string
	for _, f := range glob("/usr/share/vulkan/icd.d/*.json") {
		icds = append(icds, strings.TrimSuffix(filepath.Base(f), ".json"))
	}
	for i := range out {
		out[i].add("Vulkan drivers", strings.Join(icds, ", "))
	}
	return out
}

func disks() []Group {
	var out []Group
	for _, d := range glob("/sys/block/*/device") {
		b := filepath.Dir(d)
		g := Group{Kind: "disk", Device: filepath.Base(b), Title: read(d + "/model")}
		if g.Title == "" {
			g.Title = "Drive " + g.Device
		}
		g.add("Kernel name", g.Device)
		if n, err := strconv.ParseFloat(read(b+"/size"), 64); err == nil && n > 0 {
			g.add("Size", fmt.Sprintf("%.0f GB", n*512/1e9))
		}
		kind := "solid state"
		if read(b+"/queue/rotational") == "1" {
			kind = "hard disk"
		}
		if strings.HasPrefix(filepath.Base(b), "nvme") {
			kind = "NVMe"
		}
		g.add("Type", kind)
		g.Brief = kind
		if n, err := strconv.ParseFloat(read(b+"/size"), 64); err == nil && n > 0 {
			g.Brief = fmt.Sprintf("%.0f GB, %s", n*512/1e9, kind)
		}
		g.add("PCIe link", strings.Trim(read(d+"/device/current_link_speed")+" x"+read(d+"/device/current_link_width"), " x"))
		if n := read(b + "/queue/discard_max_bytes"); n != "" {
			trim := "supported"
			if n == "0" {
				trim = "not supported"
			}
			g.add("TRIM", trim)
		}
		out = append(out, g)
	}
	return out
}

func networks() []Group {
	var out []Group
	for _, d := range glob("/sys/class/net/*/device") {
		n := filepath.Dir(d)
		g := Group{Kind: "network", Device: filepath.Base(n), Title: pciName(read(d+"/vendor"), read(d+"/device"))}
		if g.Title == "" {
			g.Title = "Network " + g.Device
		}
		g.Brief = "Not connected"
		g.add("Kernel name", g.Device)
		g.add("Driver", link(d+"/driver"))
		g.add("State", read(n+"/operstate"))
		if mbit, err := strconv.Atoi(read(n + "/speed")); err == nil && mbit > 0 {
			g.Brief = fmt.Sprintf("Connected at %d Mbit/s", mbit)
			g.add("Link speed", fmt.Sprintf("%d Mbit/s", mbit))
		}
		if g.Brief == "Not connected" && read(n+"/operstate") == "up" {
			g.Brief = "Connected" // Wi-Fi reports no link speed here
		}
		g.add("MTU", read(n+"/mtu"))
		out = append(out, g)
	}
	return out
}

func monitors() Group {
	g := Group{Kind: "display", Title: "Displays"}
	for _, s := range glob("/sys/class/drm/card*-*/status") {
		if read(s) != "connected" {
			continue
		}
		d := filepath.Dir(s)
		_, port, _ := strings.Cut(filepath.Base(d), "-")
		edid, _ := os.ReadFile(d + "/edid")
		mode, _, _ := strings.Cut(read(d+"/modes"), "\n")
		g.add(port, strings.TrimSpace(edidName(edid)+" "+mode))
	}
	g.Brief = fmt.Sprintf("%d connected", len(g.Facts))
	return g
}

// edidName reads the display name descriptor (tag 0xFC) of an EDID block.
func edidName(b []byte) string {
	for i := 54; i+18 <= len(b) && i <= 108; i += 18 {
		if b[i] == 0 && b[i+1] == 0 && b[i+3] == 0xFC {
			name, _, _ := strings.Cut(string(b[i+5:i+18]), "\n")
			return strings.TrimSpace(name)
		}
	}
	return ""
}

func audio() Group {
	g := Group{Kind: "audio", Title: "Audio"}
	for _, l := range lines("/proc/asound/cards") {
		if id, name, ok := strings.Cut(l, "]: "); ok {
			g.add("Card "+strings.Fields(id)[0], name)
		}
	}
	g.Brief = fmt.Sprintf("%d devices", len(g.Facts))
	return g
}

func pciName(vendor, device string) string {
	vendor, device = strings.TrimPrefix(vendor, "0x"), strings.TrimPrefix(device, "0x")
	if vendor == "" {
		return ""
	}
	f, err := os.Open("/usr/share/hwdata/pci.ids")
	if err != nil {
		return vendor + ":" + device
	}
	defer f.Close()
	name := ""
	for sc := bufio.NewScanner(f); sc.Scan(); {
		l := sc.Text()
		if name == "" {
			if v, ok := strings.CutPrefix(l, vendor+"  "); ok {
				name = v
			}
			continue
		}
		if v, ok := strings.CutPrefix(l, "\t"+device+"  "); ok {
			return shortName(name, v)
		}
		if l != "" && l[0] != '\t' && l[0] != '#' {
			break
		}
	}
	return strings.TrimSpace(name + " " + device)
}

// shortName turns "Advanced Micro Devices, Inc. [AMD/ATI]" and "Navi 23 [Radeon RX 6600]"
// into "AMD Radeon RX 6600": pci.ids puts the product name in brackets.
func shortName(vendor, device string) string {
	if _, v, ok := strings.Cut(vendor, "["); ok {
		vendor = strings.FieldsFunc(v, func(r rune) bool { return r == '/' || r == ']' })[0]
	} else {
		vendor = strings.Trim(strings.Fields(vendor)[0], ",")
	}
	if _, d, ok := strings.Cut(device, "["); ok {
		device = strings.TrimSuffix(d, "]")
	}
	return vendor + " " + device
}

func read(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

func lines(path string) []string { return strings.Split(read(path), "\n") }

func glob(p string) []string {
	m, _ := filepath.Glob(p)
	return m
}

func link(path string) string {
	t, err := os.Readlink(path)
	if err != nil {
		return ""
	}
	return filepath.Base(t)
}

// keyValues keeps the first value of each key.
func keyValues(path, sep string) map[string]string {
	m := map[string]string{}
	for _, l := range lines(path) {
		k, v, _ := strings.Cut(l, sep)
		if k = strings.TrimSpace(k); m[k] == "" {
			m[k] = strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return m
}
