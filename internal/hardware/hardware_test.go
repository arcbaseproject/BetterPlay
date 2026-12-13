package hardware

import (
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestPCINameSurvivesComments(t *testing.T) {
	if _, err := os.Stat("/usr/share/hwdata/pci.ids"); err != nil {
		t.Skip("no pci.ids")
	}
	// The AMD section has comment lines before this entry.
	if got := pciName("0x1002", "0x73ff"); !strings.HasPrefix(got, "AMD Radeon RX 6600") {
		t.Errorf("got %q", got)
	}
}

func TestEDIDName(t *testing.T) {
	b := make([]byte, 128)
	copy(b[72:], "\x00\x00\x00\xfc\x00Monitor1\n     ")
	if got := edidName(b); got != "Monitor1" {
		t.Errorf("got %q", got)
	}
	if got := edidName(b[:60]); got != "" {
		t.Errorf("short EDID gave %q", got)
	}
}

func TestTopologyGroupsThreadsByCoreAndCache(t *testing.T) {
	dir := t.TempDir()
	put := func(p, v string) {
		os.MkdirAll(p[:strings.LastIndex(p, "/")], 0o755)
		if err := os.WriteFile(p, []byte(v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, v := range [][2]string{{"0,4", "0-1,4-5"}, {"1,5", "0-1,4-5"}, {"2", "2-3"}, {"", ""}, {"0,4", "0-1,4-5"}, {"1,5", "0-1,4-5"}} {
		put(dir+"/cpu"+strconv.Itoa(i)+"/topology/thread_siblings_list", v[0])
		put(dir+"/cpu"+strconv.Itoa(i)+"/cache/index3/shared_cpu_list", v[1])
	}
	want := [][][]int{{{0, 4}, {1, 5}}, {{2}}} // CPU 3 is offline
	if got := topology(dir); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
