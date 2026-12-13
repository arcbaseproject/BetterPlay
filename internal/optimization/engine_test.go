package optimization

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	gov0 = "/sys/devices/system/cpu/cpufreq/policy0/scaling_governor"
	gov1 = "/sys/devices/system/cpu/cpufreq/policy1/scaling_governor"
	epp0 = "/sys/devices/system/cpu/cpufreq/policy0/energy_performance_preference"
	epp1 = "/sys/devices/system/cpu/cpufreq/policy1/energy_performance_preference"
	swap = "/proc/sys/vm/swappiness"
	boot = "/proc/sys/kernel/random/boot_id"
)

func fake(t *testing.T) *Engine {
	t.Helper()
	root := t.TempDir()
	e := &Engine{Root: root, StateDir: root + "/state", BootFile: root + "/tmpfiles.d/b.conf"}
	os.Mkdir(root+"/tmpfiles.d", 0o755)
	for p, v := range map[string]string{
		gov0: "powersave", gov1: "powersave", epp0: "balance_performance", epp1: "balance_power",
		filepath.Dir(gov0) + "/scaling_available_governors":              "performance powersave userspace",
		filepath.Dir(gov1) + "/scaling_available_governors":              "performance powersave userspace",
		filepath.Dir(gov0) + "/energy_performance_available_preferences": "default performance balance_performance balance_power power",
		filepath.Dir(gov1) + "/energy_performance_available_preferences": "default performance balance_performance balance_power power",
		swap: "60", boot: "boot-1",
		"/sys/block/nvme0n1/queue/scheduler": "[none] mq-deadline bfq",
		"/sys/block/sda/queue/scheduler":     "none [mq-deadline] bfq",
		"/sys/block/sda/queue/rotational":    "1",
		"/sys/block/zram0/queue/scheduler":   "[none]",
	} {
		e.set(t, p, v)
	}
	// amd-pstate-epp forces EPP to performance with the performance governor.
	e.kernel = func(path, value string) error {
		if strings.HasSuffix(path, "scaling_governor") && value == "performance" {
			return os.WriteFile(root+filepath.Dir(path)+"/energy_performance_preference", []byte("performance"), 0o644)
		}
		return nil
	}
	return e
}

func (e *Engine) set(t *testing.T, p, v string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(e.Root+p), 0o755)
	if err := os.WriteFile(e.Root+p, []byte(v+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (e *Engine) want(t *testing.T, p, v string) {
	t.Helper()
	if got := readValue(e.Root + p); got != v {
		t.Errorf("%s = %q, want %q", p, got, v)
	}
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestOriginalSurvivesRepeatedApply(t *testing.T) {
	e := fake(t)
	ok(t, e.Apply([]Change{{"mem.swappiness", "100"}}, false))
	ok(t, e.Apply([]Change{{"mem.swappiness", "150"}}, false))
	e.want(t, swap, "150")
	ok(t, e.Restore([]string{"mem.swappiness"}))
	e.want(t, swap, "60")
}

func TestGovernorRestoresPerCPUSideEffects(t *testing.T) {
	e := fake(t)
	ok(t, e.Apply([]Change{{"cpu.governor", "performance"}}, false))
	e.want(t, epp1, "performance")
	ok(t, e.Restore([]string{"cpu.governor"}))
	e.want(t, gov0, "powersave")
	e.want(t, epp0, "balance_performance")
	e.want(t, epp1, "balance_power")
}

func TestFailureRollsBackWholeTransaction(t *testing.T) {
	e := fake(t)
	inner := e.kernel
	e.kernel = func(p, v string) error {
		if p == swap && v == "100" {
			return errors.New("EINVAL")
		}
		return inner(p, v)
	}
	if e.Apply([]Change{{"mem.swappiness", "100"}, {"cpu.governor", "performance"}}, true) == nil {
		t.Fatal("expected an error")
	}
	e.want(t, gov0, "powersave")
	e.want(t, epp0, "balance_performance")
	e.want(t, swap, "60")
	ov, err := e.Overview()
	ok(t, err)
	if ov.Interrupted || exists(e.BootFile) {
		t.Error("failed apply left state behind")
	}
}

func TestCrashIsUndoneByNextRun(t *testing.T) {
	e := fake(t)
	ok(t, os.MkdirAll(e.StateDir, 0o755))
	ok(t, e.save(&journal{Boot: "boot-1", Pending: []Write{{"mem.swappiness", swap, "60", "100"}}}))
	e.set(t, swap, "100")
	ok(t, e.Restore(nil))
	e.want(t, swap, "60")
}

func TestReboot(t *testing.T) {
	e := fake(t)
	ok(t, e.Apply([]Change{{"mem.swappiness", "100"}}, true))
	ok(t, e.Apply([]Change{{"storage.scheduler@sda", "bfq"}}, false))
	b, _ := os.ReadFile(e.BootFile)
	if !strings.Contains(string(b), "w "+swap+" - - - - 100\n") || strings.Contains(string(b), "scheduler") {
		t.Errorf("boot file: %s", b)
	}
	e.set(t, boot, "boot-2")
	j, err := e.load()
	ok(t, err)
	if len(j.Entries) != 1 || j.Entries[swap].Original != "60" {
		t.Errorf("entries after reboot: %v", j.Entries)
	}
	ok(t, e.Restore(nil))
	if exists(e.BootFile) {
		t.Error("boot file should be gone after restore")
	}
}

func TestRestoreForgetsRemovedDevice(t *testing.T) {
	e := fake(t)
	e.kernel = func(p, v string) error { return nil }
	ok(t, e.Apply([]Change{{"storage.scheduler@sda", "bfq"}}, false))
	ok(t, os.RemoveAll(e.Root+"/sys/block/sda"))
	ok(t, e.Restore(nil))
	j, err := e.load()
	ok(t, err)
	if len(j.Entries) != 0 {
		t.Errorf("entries = %v", j.Entries)
	}
}

func TestRejectsBadRequests(t *testing.T) {
	e := fake(t)
	for _, c := range [][]Change{
		{{"nope", "1"}},
		{{"mem.swappiness", "201"}},
		{{"mem.swappiness", "+5"}},
		{{"mem.swappiness", "5\n"}},
		{{"cpu.governor", "userspace"}},
		{{"storage.scheduler@zram0", "none"}},
		{{"storage.scheduler@../../etc", "none"}},
		{{"cpu.boost", "0"}}, // not present on this machine
		{{"mem.swappiness", "10"}, {"mem.swappiness", "20"}},
		nil,
	} {
		if e.Apply(c, false) == nil {
			t.Errorf("accepted %v", c)
		}
	}
	e.want(t, swap, "60")
}

func TestDamagedJournalStopsChanges(t *testing.T) {
	e := fake(t)
	ok(t, os.MkdirAll(e.StateDir, 0o755))
	ok(t, os.WriteFile(e.StateDir+"/journal.json", []byte("{"), 0o644))
	if e.Apply([]Change{{"mem.swappiness", "100"}}, false) == nil {
		t.Fatal("applied without a usable journal")
	}
	e.want(t, swap, "60")
}

func TestHardDiskGetsBfqRecommendation(t *testing.T) {
	ov, err := fake(t).Overview()
	ok(t, err)
	got := map[string]string{}
	for _, s := range ov.Tweaks {
		got[s.ID] = s.Recommended
	}
	if got["storage.scheduler@sda"] != "bfq" || got["storage.scheduler@nvme0n1"] != "" {
		t.Errorf("recommendations: %v", got)
	}
}

func TestRegistryIsComplete(t *testing.T) {
	ids := map[string]bool{}
	for _, tw := range registry() {
		if ids[tw.ID] {
			t.Errorf("duplicate %s", tw.ID)
		}
		ids[tw.ID] = true
		for _, s := range []string{tw.Name, tw.Category, tw.Level, tw.Risk, tw.About, tw.Effect, tw.Downside, tw.Doc, tw.glob} {
			if s == "" {
				t.Errorf("%s has an empty field", tw.ID)
			}
		}
	}
	for _, tw := range registry() {
		for _, l := range tw.linked {
			if !ids[l] {
				t.Errorf("%s links to unknown %s", tw.ID, l)
			}
		}
	}
}

func boost(t *testing.T, e *Engine, ids []string, during func()) error {
	t.Helper()
	done := make(chan struct{})
	return e.Boost(ids, func() { during(); close(done) }, done)
}

func TestBoostLastsOnlyWhileTheGameRuns(t *testing.T) {
	e := fake(t)
	e.set(t, "/proc/"+strconv.Itoa(os.Getpid())+"/comm", "helper")
	ok(t, e.Apply([]Change{{"cpu.epp", "power"}}, false)) // the user's own choice must come back
	ok(t, boost(t, e, []string{"cpu.governor", "mem.swappiness"}, func() {
		e.want(t, gov1, "performance")
		e.want(t, epp0, "performance")
		e.want(t, swap, "60") // has no game value, so a boost may not touch it
		if e.Apply([]Change{{"mem.swappiness", "100"}}, false) == nil {
			t.Error("changed settings under a running boost")
		}
		ov, err := e.Overview()
		ok(t, err)
		if !ov.GameRunning || ov.Interrupted {
			t.Errorf("running %v, interrupted %v", ov.GameRunning, ov.Interrupted)
		}
	}))
	e.want(t, gov1, "powersave")
	e.want(t, epp0, "power")
	ok(t, e.Restore(nil))
	e.want(t, epp0, "balance_performance")
}

func TestKilledBoostIsUndoneByNextRun(t *testing.T) {
	e := fake(t)
	var saved []byte
	ok(t, boost(t, e, []string{"cpu.governor"}, func() { saved, _ = os.ReadFile(e.StateDir + "/journal.json") }))
	ok(t, os.WriteFile(e.StateDir+"/journal.json", saved, 0o644))
	e.set(t, gov0, "performance")
	e.set(t, epp0, "performance")
	ok(t, e.Restore(nil))
	e.want(t, gov0, "powersave")
	e.want(t, epp0, "balance_performance")
}

func TestSwitches(t *testing.T) {
	static := map[string]Tweak{}
	for _, tw := range registry() {
		static[tw.ID] = tw
	}
	for id, s := range switches {
		tw, found := static[id]
		if !found {
			t.Errorf("switch for unknown tweak %s", id)
			continue
		}
		if !slices.Contains([]string{"games", "fix", "transfers"}, s.Goal) {
			t.Errorf("%s switch has goal %q, which no page shows", id, s.Goal)
		}
		if s.Title == "" || s.Why == "" || s.Cost == "" {
			t.Errorf("%s switch has an empty text", id)
		}
		if tw.Max == 0 && len(tw.Options) == 0 {
			continue // options come from the running kernel
		}
		for _, v := range append([]string{s.On}, s.off...) {
			if err := tw.Validate(v); err != nil && tw.optionsFile == "" {
				t.Error(err)
			}
		}
	}

	e := fake(t)
	for _, tw := range Tweaks(e.Root) {
		switch tw.ID {
		case "cpu.governor": // no schedutil here, so off must fall back
			if tw.Switch == nil || tw.Switch.Off != "powersave" {
				t.Errorf("governor switch: %+v", tw.Switch)
			}
		case "mem.swappiness":
			if tw.Switch != nil {
				t.Error("offered the zram switch without zram")
			}
		}
	}
}

func TestEmptySATAPortsAreLeftOut(t *testing.T) {
	e := fake(t)
	for _, host := range []string{"host0", "host1"} {
		e.set(t, "/sys/class/scsi_host/"+host+"/link_power_management_policy", "max_performance")
	}
	os.MkdirAll(e.Root+"/sys/class/scsi_host/host1/device/target1:0:0", 0o755)
	var got []string
	for _, tw := range Tweaks(e.Root) {
		if strings.HasPrefix(tw.ID, "storage.sata_alpm") {
			got = append(got, tw.Device)
		}
	}
	if !slices.Equal(got, []string{"host1"}) {
		t.Errorf("got %v", got)
	}
}
