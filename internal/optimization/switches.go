package optimization

import "strings"

// Switch presents a tweak as a plain on/off choice.
type Switch struct {
	Goal  string `json:"goal"` // games, fix, transfers
	Title string `json:"title"`
	Why   string `json:"why"`
	Cost  string `json:"cost"` // of having it on
	On    string `json:"on"`
	// Off is used when there is no earlier value to go back to, because the
	// system already had the optimized one.
	Off string `json:"off"`

	off      []string // first one this machine supports
	zramOnly bool
}

// switches is keyed by tweak ID without a device.
var switches = map[string]Switch{
	"cpu.governor":          {Goal: "games", Title: "Keep the processor fast", Why: "Can smooth out frame times in games limited by the processor.", Cost: "More heat and power use.", On: "performance", off: []string{"schedutil", "powersave"}},
	"cpu.boost":             {Goal: "games", Title: "Processor boost", Why: "Lets the processor run above its base speed.", Cost: "More heat and fan noise.", On: "1", off: []string{"0"}},
	"cpu.intel_no_turbo":    {Goal: "games", Title: "Intel turbo", Why: "Lets the processor run above its base speed.", Cost: "More heat and fan noise.", On: "0", off: []string{"1"}},
	"cpu.autogroup":         {Goal: "games", Title: "Protect the desktop from heavy background jobs", Why: "Stops one busy terminal from starving everything else.", Cost: "Process priorities set by hand only count within one session.", On: "1", off: []string{"0"}},
	"cpu.nmi_watchdog":      {Goal: "games", Title: "Turn off the lockup detector", Why: "Removes a small periodic interrupt.", Cost: "If the system freezes hard, there is no report of why.", On: "0", off: []string{"1"}},
	"gpu.amd_level":         {Goal: "games", Title: "Keep the graphics card fast", Why: "Can reduce stutter in light games that let the card slow down.", Cost: "Wastes power when idle and can lower peak speed in demanding games.", On: "high", off: []string{"auto"}},
	"mem.swappiness":        {Goal: "games", Title: "Prefer compressed memory", Why: "Uses fast zram swap before throwing away cached files.", Cost: "Uses a little processor time when memory fills up.", On: "150", off: []string{"60"}, zramOnly: true},
	"mem.page_cluster":      {Goal: "games", Title: "Faster return from compressed memory", Why: "Reads back only the page that is needed.", Cost: "Slower if you also swap to a hard disk.", On: "0", off: []string{"3"}, zramOnly: true},
	"mem.compaction":        {Goal: "games", Title: "Stop background memory defragmenting", Why: "Avoids the short stalls it can cause.", Cost: "Large memory blocks may be put together at a worse moment instead.", On: "0", off: []string{"20"}},
	"mem.watermark_boost":   {Goal: "games", Title: "Stop memory cleanup bursts", Why: "Avoids extra cleanup when memory gets fragmented.", Cost: "Large memory blocks get harder to find after long uptime.", On: "0", off: []string{"15000"}},
	"mem.max_map_count":     {Goal: "fix", Title: "Windows games that crash", Why: "Raises a memory limit that a few Proton games hit. Does not change speed.", Cost: "A broken program can use more memory before it is stopped.", On: "1048576", off: []string{"65530"}},
	"net.congestion":        {Goal: "transfers", Title: "Faster uploads", Why: "Uses BBR, which can help on long or unreliable connections. Does not change ping.", Cost: "Can crowd out other devices on your connection.", On: "bbr", off: []string{"cubic"}},
	"net.slow_start_idle":   {Goal: "transfers", Title: "Keep connections fast after a pause", Why: "Stops transfers from slowing down again after an idle moment.", Cost: "Can send too much at once if the network changed meanwhile.", On: "0", off: []string{"1"}},
	"net.mtu_probing":       {Goal: "fix", Title: "Connections that hang", Why: "Finds a working packet size when a network hides it.", Cost: "Affected connections may use slightly smaller packets.", On: "1", off: []string{"0"}},
	"power.aspm":            {Goal: "games", Title: "Keep PCIe links awake", Why: "Avoids wake-up delay for graphics, drives and network cards.", Cost: "Higher idle power use.", On: "performance", off: []string{"default"}},
	"power.usb_autosuspend": {Goal: "fix", Title: "Mouse, headset or controller lags after a pause", Why: "Keeps USB devices awake. Plug the device in again after turning this on.", Cost: "Higher idle power use, mostly on laptops.", On: "-1", off: []string{"2"}},
}

func (t *Tweak) attachSwitch(root string) {
	id, _, _ := strings.Cut(t.ID, "@")
	s, ok := switches[id]
	if !ok || s.zramOnly && !swapOnZram(root) {
		return
	}
	for _, off := range s.off {
		if t.Validate(off) == nil {
			s.Off = off
			break
		}
	}
	// With no valid values the tweak is missing here and shows as unavailable.
	if t.Validate(s.On) == nil && s.Off != "" || len(t.paths(root)) == 0 {
		t.Switch = &s
	}
}
