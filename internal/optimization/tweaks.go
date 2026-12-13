// Package optimization holds the tweak registry and the transactional engine
// that applies it. The GUI and the root helper compile in the same registry,
// so the helper only ever accepts tweak IDs, never paths or commands.
package optimization

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	vmDoc    = "https://docs.kernel.org/admin-guide/sysctl/vm.html"
	kernDoc  = "https://docs.kernel.org/admin-guide/sysctl/kernel.html"
	netDoc   = "https://docs.kernel.org/admin-guide/sysctl/net.html"
	ipDoc    = "https://docs.kernel.org/networking/ip-sysctl.html"
	thpDoc   = "https://docs.kernel.org/admin-guide/mm/transhuge.html"
	zswapDoc = "https://docs.kernel.org/admin-guide/mm/zswap.html"
	blockDoc = "https://docs.kernel.org/admin-guide/abi-stable.html"
	pstate   = "https://docs.kernel.org/admin-guide/pm/intel_pstate.html"
)

// Tweak is one kernel setting. Everything is a value written to one or more
// files under /sys or /proc/sys.
type Tweak struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Level    string `json:"level"` // basic, advanced, expert
	Risk     string `json:"risk"`  // low, medium, high
	About    string `json:"about"`
	Effect   string `json:"effect"`
	Downside string `json:"downside"`
	Doc      string `json:"doc"`
	Unit     string `json:"unit,omitempty"`
	Device   string `json:"device,omitempty"`

	Options []string `json:"options"`
	Min     int      `json:"min"`
	Max     int      `json:"max"`

	// Game is the value a game boost uses while a game runs. Only low-risk
	// performance settings have one, because boosts need no password.
	Game string `json:"game"`

	Switch *Switch `json:"switch"`

	glob        string
	perDevice   bool                           // one tweak instance per glob match
	optionsFile string                         // file listing valid values, next to the value file
	exclude     []string                       // values the kernel lists but that cannot be verified or are unsafe
	managers    []string                       // daemons that overwrite this setting
	linked      []string                       // tweaks whose value the kernel changes as a side effect
	skip        func(root, device string) bool // leaves out devices where the setting has no use
	unavailable func(root, current string) string
	recommend   func(root string, t Tweak) (value, reason string)
}

var onOff = []string{"0", "1"}

var powerDaemons = []string{"power-profiles-daemon", "tuned", "tlp", "auto-cpufreq", "gamemoded"}

func registry() []Tweak {
	return []Tweak{
		// CPU
		{ID: "cpu.governor", Game: "performance", Name: "CPU frequency governor", Category: "cpu", Level: "basic", Risk: "low",
			About:    "Chooses how the kernel picks CPU clock speeds.",
			Effect:   "performance holds high clocks and can reduce frametime spikes in CPU-limited games.",
			Downside: "More heat and power. On thermally limited machines it can lower sustained clocks. With amd-pstate-epp and intel_pstate it also forces the energy preference.",
			Doc:      "https://docs.kernel.org/admin-guide/pm/cpufreq.html",
			glob:     "/sys/devices/system/cpu/cpufreq/policy*/scaling_governor", optionsFile: "scaling_available_governors",
			exclude: []string{"userspace"}, managers: powerDaemons, linked: []string{"cpu.epp"}},
		{ID: "cpu.epp", Name: "Energy performance preference", Category: "cpu", Level: "basic", Risk: "low",
			About:    "Hint to the CPU firmware on how eagerly to raise clocks.",
			Effect:   "performance and balance_performance ramp clocks faster under bursty load.",
			Downside: "Higher idle and light-load power. The kernel rejects other values while the governor is performance.",
			Doc:      "https://docs.kernel.org/admin-guide/pm/amd-pstate.html",
			glob:     "/sys/devices/system/cpu/cpufreq/policy*/energy_performance_preference", optionsFile: "energy_performance_available_preferences",
			exclude: []string{"default"}, managers: powerDaemons},
		{ID: "cpu.boost", Game: "1", Name: "CPU boost", Category: "cpu", Level: "basic", Risk: "low",
			About:    "Allows clocks above the base frequency.",
			Effect:   "On gives the highest single-thread speed. Off cuts heat and fan noise.",
			Downside: "Turning it off costs a large share of gaming performance.",
			Doc:      "https://docs.kernel.org/admin-guide/pm/cpufreq.html",
			Options:  onOff, glob: "/sys/devices/system/cpu/cpufreq/boost", managers: powerDaemons,
			recommend: always("1", "Games depend on single-thread speed, which needs boost.")},
		{ID: "cpu.intel_no_turbo", Game: "0", Name: "Disable Intel turbo", Category: "cpu", Level: "basic", Risk: "low",
			About: "Intel P-state switch that forbids turbo frequencies.", Effect: "On cuts heat and fan noise. Off allows full speed.",
			Downside: "Turning it on costs a large share of gaming performance.", Doc: pstate,
			Options: onOff, glob: "/sys/devices/system/cpu/intel_pstate/no_turbo", managers: powerDaemons,
			recommend: always("0", "Games depend on single-thread speed, which needs turbo.")},
		{ID: "cpu.intel_min_perf", Name: "Intel minimum performance", Category: "cpu", Level: "advanced", Risk: "low",
			About: "Lowest performance level intel_pstate may select, as a percentage of maximum.", Effect: "A higher floor shortens clock ramp-up.",
			Downside: "Raises idle power and heat.", Doc: pstate, Unit: "%", Min: 1, Max: 100,
			glob: "/sys/devices/system/cpu/intel_pstate/min_perf_pct", managers: powerDaemons},
		{ID: "cpu.intel_max_perf", Name: "Intel maximum performance", Category: "cpu", Level: "advanced", Risk: "low",
			About: "Highest performance level intel_pstate may select, as a percentage of maximum.", Effect: "A lower ceiling makes the machine quieter and cooler.",
			Downside: "Caps CPU speed.", Doc: pstate, Unit: "%", Min: 20, Max: 100,
			glob: "/sys/devices/system/cpu/intel_pstate/max_perf_pct", managers: powerDaemons},
		{ID: "cpu.idle_governor", Name: "CPU idle governor", Category: "cpu", Level: "expert", Risk: "medium",
			About: "Predicts how deeply an idle core should sleep.", Effect: "teo can pick better sleep states than menu under timer-heavy loads. The result depends on the workload.",
			Downside: "May raise power use or wake latency on some systems. Measure before keeping it.",
			Doc:      "https://docs.kernel.org/admin-guide/pm/cpuidle.html",
			glob:     "/sys/devices/system/cpu/cpuidle/current_governor", optionsFile: "available_governors"},
		{ID: "cpu.autogroup", Name: "Scheduler autogrouping", Category: "cpu", Level: "advanced", Risk: "low",
			About: "Groups tasks by session so one busy terminal cannot starve the desktop.", Effect: "Helps when compiling or encoding while playing.",
			Downside: "Nice values only count inside a session while this is on.",
			Doc:      "https://man7.org/linux/man-pages/man7/sched.7.html", Options: onOff, glob: "/proc/sys/kernel/sched_autogroup_enabled"},
		{ID: "cpu.nmi_watchdog", Name: "NMI watchdog", Category: "cpu", Level: "advanced", Risk: "low",
			About: "Uses a CPU performance counter to detect hard lockups.", Effect: "Off frees the counter and removes a small periodic interrupt.",
			Downside: "Hard lockups no longer produce a kernel report.", Doc: kernDoc, Options: onOff, glob: "/proc/sys/kernel/nmi_watchdog"},

		// Memory
		{ID: "mem.swappiness", Name: "Swappiness", Category: "memory", Level: "basic", Risk: "low",
			About: "Relative cost of swapping against dropping file cache. 100 means equal cost.", Effect: "High values suit zram. Low values suit swap on disk.",
			Downside: "The wrong direction causes stutter when memory runs short. No effect while memory is free.",
			Doc:      vmDoc, Min: 0, Max: 200, glob: "/proc/sys/vm/swappiness",
			recommend: func(root string, t Tweak) (string, string) {
				cur, err := strconv.Atoi(readValue(root + t.glob))
				if err == nil && cur < 100 && swapOnZram(root) {
					return "150", "Swap is on zram, which is faster than re-reading files. The kernel docs suggest values above 100 for this case."
				}
				return "", ""
			}},
		{ID: "mem.page_cluster", Name: "Swap read-ahead", Category: "memory", Level: "advanced", Risk: "low",
			About: "Pages read from swap at once, as a power of two.", Effect: "0 reads single pages, which lowers swap-in latency on zram.",
			Downside: "Low values slow swap on hard disks.", Doc: vmDoc, Min: 0, Max: 5, glob: "/proc/sys/vm/page-cluster",
			recommend: func(root string, t Tweak) (string, string) {
				if swapOnZram(root) {
					return "0", "zram has no seek cost, so reading extra pages only adds latency."
				}
				return "", ""
			}},
		{ID: "mem.vfs_cache_pressure", Name: "Directory cache pressure", Category: "memory", Level: "advanced", Risk: "low",
			About: "How readily the kernel drops cached file names and inodes.", Effect: "Below 100 keeps them longer, which helps repeated directory scans.",
			Downside: "Low values hold memory that programs could use.", Doc: vmDoc, Min: 10, Max: 500, glob: "/proc/sys/vm/vfs_cache_pressure"},
		{ID: "mem.dirty_ratio", Name: "Dirty page limit", Category: "memory", Level: "advanced", Risk: "medium",
			About: "Share of available memory that may hold unwritten data before writers block.", Effect: "Lower values shorten the stall when a large write is flushed.",
			Downside: "Lower values reduce write throughput. Higher values lose more data on power failure.",
			Doc:      vmDoc, Unit: "%", Min: 2, Max: 50, glob: "/proc/sys/vm/dirty_ratio", unavailable: bytesMode("vm.dirty_bytes")},
		{ID: "mem.dirty_background_ratio", Name: "Background writeback start", Category: "memory", Level: "advanced", Risk: "low",
			About: "Share of available memory at which the kernel starts writing in the background.", Effect: "Lower values spread writes out. Keep it below the dirty page limit.",
			Downside: "Very low values cause more frequent disk activity.", Doc: vmDoc, Unit: "%", Min: 1, Max: 50,
			glob: "/proc/sys/vm/dirty_background_ratio", unavailable: bytesMode("vm.dirty_background_bytes")},
		{ID: "mem.dirty_expire", Name: "Dirty page age", Category: "memory", Level: "expert", Risk: "medium",
			About: "How long data may stay unwritten.", Effect: "Longer ages batch writes together.", Downside: "Longer ages lose more data on a crash.",
			Doc: vmDoc, Unit: "cs", Min: 100, Max: 6000, glob: "/proc/sys/vm/dirty_expire_centisecs"},
		{ID: "mem.dirty_writeback", Name: "Writeback interval", Category: "memory", Level: "expert", Risk: "medium",
			About: "How often the kernel wakes to write old data.", Effect: "Longer intervals mean fewer disk wake-ups.", Downside: "Longer intervals lose more data on a crash.",
			Doc: vmDoc, Unit: "cs", Min: 100, Max: 6000, glob: "/proc/sys/vm/dirty_writeback_centisecs"},
		{ID: "mem.watermark_scale", Name: "Reclaim head start", Category: "memory", Level: "advanced", Risk: "low",
			About: "How early background reclaim starts, in units of 0.01% of memory.", Effect: "Higher values make it less likely that a game must wait for memory to be freed.",
			Downside: "Keeps more memory unused.", Doc: vmDoc, Min: 1, Max: 1000, glob: "/proc/sys/vm/watermark_scale_factor"},
		{ID: "mem.watermark_boost", Name: "Fragmentation reclaim boost", Category: "memory", Level: "expert", Risk: "low",
			About: "Extra reclaim after memory becomes fragmented.", Effect: "0 turns the extra reclaim bursts off.", Downside: "Huge pages become harder to allocate over time.",
			Doc: vmDoc, Min: 0, Max: 30000, glob: "/proc/sys/vm/watermark_boost_factor"},
		{ID: "mem.compaction", Game: "0", Name: "Proactive compaction", Category: "memory", Level: "advanced", Risk: "low",
			About: "How hard the kernel defragments memory in the background.", Effect: "0 stops background compaction and its latency spikes.",
			Downside: "Huge page allocation may then compact on demand instead.", Doc: vmDoc, Min: 0, Max: 100, glob: "/proc/sys/vm/compaction_proactiveness"},
		{ID: "mem.max_map_count", Name: "Memory map limit", Category: "memory", Level: "basic", Risk: "low",
			About: "How many memory mappings one process may hold.", Effect: "Stops some Windows games under Proton from crashing. It does not change speed.",
			Downside: "A runaway process can use more kernel memory.", Doc: vmDoc, Min: 65530, Max: 2147483642, glob: "/proc/sys/vm/max_map_count",
			recommend: func(root string, t Tweak) (string, string) {
				if n, err := strconv.Atoi(readValue(root + t.glob)); err == nil && n < 1048576 {
					return "1048576", "Some Proton games exceed the kernel default of 65530. Arch and Fedora ship a raised limit."
				}
				return "", ""
			}},
		{ID: "mem.thp", Name: "Transparent huge pages", Category: "memory", Level: "advanced", Risk: "medium",
			About: "Backs memory with 2 MB pages instead of 4 KB pages.", Effect: "always can speed up memory-heavy games by reducing TLB misses.",
			Downside: "Can waste memory and add stalls while pages are assembled. madvise limits it to programs that ask.",
			Doc:      thpDoc, glob: "/sys/kernel/mm/transparent_hugepage/enabled"},
		{ID: "mem.thp_defrag", Name: "Huge page allocation effort", Category: "memory", Level: "expert", Risk: "medium",
			About: "Whether a program waits while the kernel assembles a huge page.", Effect: "defer and defer+madvise avoid stalls in programs that did not ask for huge pages.",
			Downside: "always can stall a game mid-frame.", Doc: thpDoc, glob: "/sys/kernel/mm/transparent_hugepage/defrag"},
		{ID: "mem.thp_shmem", Name: "Huge pages for shared memory", Category: "memory", Level: "expert", Risk: "medium",
			About: "Huge page policy for shared memory, which graphics buffers can use.", Effect: "advise limits it to programs that ask.",
			Downside: "always and force can waste a lot of memory.", Doc: thpDoc, glob: "/sys/kernel/mm/transparent_hugepage/shmem_enabled",
			exclude: []string{"deny", "force"}},
		{ID: "mem.khugepaged_defrag", Name: "Background huge page defrag", Category: "memory", Level: "expert", Risk: "low",
			About: "Lets khugepaged compact memory to build huge pages.", Effect: "Off removes that background work.", Downside: "Fewer huge pages on long-running systems.",
			Doc: thpDoc, Options: onOff, glob: "/sys/kernel/mm/transparent_hugepage/khugepaged/defrag"},
		{ID: "mem.khugepaged_none", Name: "Empty pages allowed per huge page", Category: "memory", Level: "expert", Risk: "low",
			About: "How many unused small pages may be merged into one huge page.", Effect: "Lower values waste less memory when huge pages are set to always.",
			Downside: "Fewer huge pages.", Doc: thpDoc, Min: 0, Max: 511, glob: "/sys/kernel/mm/transparent_hugepage/khugepaged/max_ptes_none"},
		{ID: "mem.lru_min_ttl", Name: "Working set protection", Category: "memory", Level: "expert", Risk: "medium",
			About: "Protects memory used within this time from reclaim (multi-gen LRU).", Effect: "Prevents thrashing: the system stays responsive when memory runs out.",
			Downside: "The out-of-memory killer acts sooner.", Doc: "https://docs.kernel.org/admin-guide/mm/multigen_lru.html",
			Unit: "ms", Min: 0, Max: 5000, glob: "/sys/kernel/mm/lru_gen/min_ttl_ms"},
		{ID: "mem.zswap", Name: "Zswap", Category: "memory", Level: "advanced", Risk: "low",
			About: "Compressed memory cache in front of disk swap.", Effect: "Fewer slow disk swaps when memory runs short.", Downside: "Pointless on top of zram: pages are compressed twice.",
			Doc: zswapDoc, Options: []string{"N", "Y"}, glob: "/sys/module/zswap/parameters/enabled",
			recommend: func(root string, t Tweak) (string, string) {
				if swapOnZram(root) {
					return "N", "Swap is on zram, which already compresses memory."
				}
				return "", ""
			}},
		{ID: "mem.zswap_pool", Name: "Zswap pool limit", Category: "memory", Level: "expert", Risk: "low",
			About: "Largest share of memory zswap may use.", Effect: "A larger pool delays disk swap.", Downside: "Leaves less memory for programs.",
			Doc: zswapDoc, Unit: "%", Min: 1, Max: 50, glob: "/sys/module/zswap/parameters/max_pool_percent"},
		{ID: "mem.zswap_shrinker", Name: "Zswap shrinker", Category: "memory", Level: "expert", Risk: "low",
			About: "Writes cold zswap pages to disk before the pool is full.", Effect: "Frees memory earlier under pressure.", Downside: "More disk writes.",
			Doc: zswapDoc, Options: []string{"N", "Y"}, glob: "/sys/module/zswap/parameters/shrinker_enabled"},

		// Storage
		{ID: "storage.scheduler", Name: "I/O scheduler", Category: "storage", Level: "basic", Risk: "low",
			About: "Orders requests to this drive.", Effect: "bfq keeps hard disks responsive. none has the least overhead on NVMe. kyber and mq-deadline limit latency under mixed load.",
			Downside: "bfq costs CPU time on fast drives.", Doc: "https://docs.kernel.org/block/switching-sched.html",
			glob: "/sys/block/*/queue/scheduler", perDevice: true,
			recommend: func(root string, t Tweak) (string, string) {
				if readValue(root+"/sys/block/"+t.Device+"/queue/rotational") == "1" && slices.Contains(t.Options, "bfq") {
					return "bfq", "This is a spinning disk, where request order matters most."
				}
				return "", ""
			}},
		{ID: "storage.read_ahead", Name: "Read-ahead", Category: "storage", Level: "advanced", Risk: "low",
			About: "Data read ahead of a sequential read.", Effect: "Larger values help hard disks load big files.", Downside: "Wasted reads and memory on random access.",
			Doc: blockDoc, Options: []string{"0", "64", "128", "256", "512", "1024", "2048", "4096"}, Unit: "KB", glob: "/sys/block/*/queue/read_ahead_kb", perDevice: true},
		{ID: "storage.rq_affinity", Name: "I/O completion CPU", Category: "storage", Level: "expert", Risk: "low",
			About: "0 completes requests on any CPU, 1 in the CPU group that issued them, 2 on the exact CPU.", Effect: "2 can improve cache use on fast drives.",
			Downside: "2 adds interrupts between cores.", Doc: blockDoc, Options: []string{"0", "1", "2"}, glob: "/sys/block/*/queue/rq_affinity", perDevice: true},
		{ID: "storage.nomerges", Name: "Request merging", Category: "storage", Level: "expert", Risk: "low",
			About: "0 merges adjacent requests, 1 tries simple merges only, 2 never merges.", Effect: "Less merging saves a little CPU on random loads.",
			Downside: "Sequential throughput can drop.", Doc: blockDoc, Options: []string{"0", "1", "2"}, glob: "/sys/block/*/queue/nomerges", perDevice: true},
		{ID: "storage.wbt", Name: "Writeback throttle target", Category: "storage", Level: "expert", Risk: "low",
			About: "Read latency the kernel protects by slowing background writes. 0 turns it off.", Effect: "Keeps reads fast while a game installs or updates.",
			Downside: "Low targets slow large writes.", Doc: blockDoc, Unit: "µs", Min: 0, Max: 200000, glob: "/sys/block/*/queue/wbt_lat_usec", perDevice: true},
		{ID: "storage.sata_alpm", Name: "SATA link power management", Category: "storage", Level: "advanced", Risk: "medium",
			About: "Lets the SATA link sleep when idle.", Effect: "max_performance avoids wake-up delays. med_power_with_dipm saves laptop power.",
			Downside: "Some drives misbehave with power saving on.", Doc: "https://docs.kernel.org/admin-guide/abi-testing.html",
			Options: []string{"max_performance", "medium_power", "med_power_with_dipm"}, glob: "/sys/class/scsi_host/*/link_power_management_policy", perDevice: true,
			skip: func(root, host string) bool { // port with nothing plugged in
				m, _ := filepath.Glob(root + "/sys/class/scsi_host/" + host + "/device/target*")
				return len(m) == 0
			},
			unavailable: func(_, cur string) string {
				if cur == "keep_firmware_settings" {
					return "This port uses firmware settings, which the kernel cannot return to after a change."
				}
				return ""
			}},

		// Network
		{ID: "net.congestion", Name: "TCP congestion control", Category: "network", Level: "basic", Risk: "low",
			About: "How TCP picks its sending speed.", Effect: "bbr can raise upload throughput on lossy or long links. Affects uploads from this PC only.",
			Downside: "bbr can crowd out other traffic. Most games use UDP, so ping does not change.", Doc: ipDoc,
			Options: []string{"bbr"}, optionsFile: "tcp_available_congestion_control", glob: "/proc/sys/net/ipv4/tcp_congestion_control"},
		{ID: "net.qdisc", Name: "Default queue discipline", Category: "network", Level: "advanced", Risk: "low",
			About: "Packet scheduler for network interfaces created after the change.", Effect: "fq_codel and cake keep latency low while uploading. fq suits bbr.",
			Downside: "Existing interfaces keep their current one until they are recreated.", Doc: netDoc,
			Options: []string{"fq_codel", "fq", "cake", "pfifo_fast"}, glob: "/proc/sys/net/core/default_qdisc",
			recommend: func(root string, t Tweak) (string, string) {
				if readValue(root+t.glob) == "pfifo_fast" {
					return "fq_codel", "pfifo_fast lets uploads delay game traffic."
				}
				return "", ""
			}},
		{ID: "net.slow_start_idle", Name: "TCP slow start after idle", Category: "network", Level: "advanced", Risk: "low",
			About: "Resets connection speed after a pause.", Effect: "Off keeps long-lived connections fast after a pause.", Downside: "Can send a burst into a changed network path.",
			Doc: ipDoc, Options: onOff, glob: "/proc/sys/net/ipv4/tcp_slow_start_after_idle"},
		{ID: "net.mtu_probing", Name: "TCP MTU probing", Category: "network", Level: "advanced", Risk: "low",
			About: "0 is off, 1 probes when a black hole is detected, 2 always probes.", Effect: "1 fixes connections that hang on links with broken MTU discovery.",
			Downside: "2 can settle on a smaller packet size than needed.", Doc: ipDoc, Options: []string{"0", "1", "2"}, glob: "/proc/sys/net/ipv4/tcp_mtu_probing"},
		{ID: "net.fastopen", Name: "TCP Fast Open", Category: "network", Level: "advanced", Risk: "low",
			About: "Sends data in the first packet. 1 is client, 2 is server, 3 is both.", Effect: "Saves a round trip when reconnecting to supporting servers.",
			Downside: "Some middleboxes drop these packets.", Doc: ipDoc, Options: []string{"0", "1", "2", "3"}, glob: "/proc/sys/net/ipv4/tcp_fastopen"},
		{ID: "net.ecn", Name: "TCP ECN", Category: "network", Level: "advanced", Risk: "low",
			About: "Lets routers signal congestion without dropping packets. 0 is off, 1 requests it, 2 accepts it.", Effect: "1 reduces retransmits where the network supports it.",
			Downside: "A few old networks block it.", Doc: ipDoc, Options: []string{"0", "1", "2"}, glob: "/proc/sys/net/ipv4/tcp_ecn"},
		{ID: "net.rmem_max", Name: "Maximum receive buffer", Category: "network", Level: "expert", Risk: "low",
			About: "Largest receive buffer a program may request.", Effect: "Helps high-speed UDP and QUIC transfers. TCP tunes itself separately.", Downside: "Programs can use more memory.",
			Doc: netDoc, Unit: "B", Min: 212992, Max: 67108864, glob: "/proc/sys/net/core/rmem_max"},
		{ID: "net.wmem_max", Name: "Maximum send buffer", Category: "network", Level: "expert", Risk: "low",
			About: "Largest send buffer a program may request.", Effect: "Helps high-speed UDP and QUIC transfers.", Downside: "Programs can use more memory.",
			Doc: netDoc, Unit: "B", Min: 212992, Max: 67108864, glob: "/proc/sys/net/core/wmem_max"},
		{ID: "net.backlog", Name: "Receive backlog", Category: "network", Level: "expert", Risk: "low",
			About: "Packets queued per CPU when they arrive faster than they are processed.", Effect: "Prevents drops on links above 1 Gbit/s.", Downside: "Too large a queue adds delay.",
			Doc: netDoc, Min: 1000, Max: 65536, glob: "/proc/sys/net/core/netdev_max_backlog"},

		// GPU
		{ID: "gpu.amd_level", Game: "high", Name: "AMD GPU performance level", Category: "gpu", Level: "basic", Risk: "low",
			About: "Clock policy of the amdgpu driver. It stays inside the vendor's limits.", Effect: "high stops clocks from dropping between frames, which can help in light games that stutter.",
			Downside: "high wastes power and heat at idle and can lower peak boost. low is slow.", Doc: "https://docs.kernel.org/gpu/amdgpu/thermal.html",
			Options: []string{"auto", "low", "high"}, glob: "/sys/class/drm/card*/device/power_dpm_force_performance_level", perDevice: true, managers: []string{"gamemoded", "lact", "corectrl"},
			recommend: always("auto", "The driver already raises clocks under load.")},

		// Power
		{ID: "power.aspm", Name: "PCIe power saving", Category: "power", Level: "advanced", Risk: "medium",
			About: "Lets PCIe links sleep when idle.", Effect: "performance avoids wake-up latency for GPU, NVMe and network cards.",
			Downside: "performance raises idle power. powersupersave can make some devices unstable.", Doc: "https://docs.kernel.org/admin-guide/kernel-parameters.html",
			glob: "/sys/module/pcie_aspm/parameters/policy", managers: []string{"tlp", "tuned"}},
		{ID: "power.usb_autosuspend", Name: "USB autosuspend delay", Category: "power", Level: "advanced", Risk: "low",
			About: "Idle time before a USB device sleeps. -1 turns it off. Applies to devices plugged in afterwards.", Effect: "-1 fixes mice, DACs and controllers that lag or drop out after a pause.",
			Downside: "Higher idle power on laptops.", Doc: "https://docs.kernel.org/driver-api/usb/power-management.html",
			Unit: "s", Min: -1, Max: 600, glob: "/sys/module/usbcore/parameters/autosuspend", managers: []string{"tlp"}},
		{ID: "power.hda", Name: "Audio codec power saving", Category: "power", Level: "advanced", Risk: "low",
			About: "Idle time before the onboard audio chip sleeps. 0 keeps it awake.", Effect: "0 stops pops and cut-off starts of sounds.", Downside: "Slightly higher idle power.",
			Doc: "https://docs.kernel.org/sound/designs/powersave.html", Unit: "s", Min: 0, Max: 600, glob: "/sys/module/snd_hda_intel/parameters/power_save", managers: []string{"tlp", "tuned"}},
	}
}

func always(value, reason string) func(string, Tweak) (string, string) {
	return func(string, Tweak) (string, string) { return value, reason }
}

// Writing a *_ratio sysctl zeroes its *_bytes twin, which restore could not undo.
func bytesMode(twin string) func(string, string) string {
	return func(_, cur string) string {
		if cur == "0" {
			return "This system limits dirty pages by size (" + twin + "), so the percentage is inactive."
		}
		return ""
	}
}

func swapOnZram(root string) bool {
	return strings.Contains(readValue(root+"/proc/swaps"), "/dev/zram")
}

// Tweaks expands the registry for this machine: per-device tweaks become one
// entry per device, and options the kernel lists at runtime are filled in.
func Tweaks(root string) []Tweak {
	var out []Tweak
	for _, t := range registry() {
		paths := t.paths(root)
		if !t.perDevice || len(paths) == 0 {
			t.loadOptions(root, paths)
			t.attachSwitch(root)
			out = append(out, t)
			continue
		}
		for _, p := range paths {
			d := t
			d.Device = deviceName(t.glob, p)
			if strings.HasPrefix(d.Device, "zram") || strings.HasPrefix(d.Device, "loop") || strings.HasPrefix(d.Device, "dm-") {
				continue
			}
			if d.skip != nil && d.skip(root, d.Device) {
				continue
			}
			d.ID += "@" + d.Device
			d.glob = p
			d.loadOptions(root, []string{p})
			d.attachSwitch(root)
			out = append(out, d)
		}
	}
	return out
}

// paths returns matches without the root prefix.
func (t Tweak) paths(root string) []string {
	m, _ := filepath.Glob(root + t.glob)
	for i := range m {
		m[i] = strings.TrimPrefix(m[i], root)
	}
	return m
}

func deviceName(glob, path string) string {
	for i, part := range strings.Split(glob, "/") {
		if strings.Contains(part, "*") {
			return strings.Split(path, "/")[i]
		}
	}
	return ""
}

func (t *Tweak) loadOptions(root string, paths []string) {
	t.Options = slices.Clone(t.Options)
	if len(paths) == 0 {
		return
	}
	var listed string
	if t.optionsFile != "" {
		listed = readValue(filepath.Join(filepath.Dir(root+paths[0]), t.optionsFile))
	} else if raw := readRaw(root + paths[0]); strings.Contains(raw, "[") {
		listed = strings.NewReplacer("[", "", "]", "").Replace(raw)
	}
	for _, o := range strings.Fields(listed) {
		if !slices.Contains(t.Options, o) && !slices.Contains(t.exclude, o) {
			t.Options = append(t.Options, o)
		}
	}
}

// Validate reports whether value is allowed for this tweak.
func (t Tweak) Validate(value string) error {
	if t.Max > t.Min {
		n, err := strconv.Atoi(value)
		if err != nil || strconv.Itoa(n) != value || n < t.Min || n > t.Max {
			return fmt.Errorf("%s: %q must be a whole number from %d to %d", t.Name, value, t.Min, t.Max)
		}
		return nil
	}
	if !slices.Contains(t.Options, value) {
		return fmt.Errorf("%s: %q is not one of %s", t.Name, value, strings.Join(t.Options, ", "))
	}
	return nil
}

func readRaw(path string) string {
	b, _ := os.ReadFile(path)
	return strings.TrimSpace(string(b))
}

// readValue resolves the kernel's "a [b] c" selection format to "b".
func readValue(path string) string {
	s := readRaw(path)
	if i := strings.IndexByte(s, '['); i >= 0 {
		if j := strings.IndexByte(s[i:], ']'); j > 0 {
			return s[i+1 : i+j]
		}
	}
	return s
}
