package monitoring

import "testing"

func TestCPUTimesCountsIOWaitAsIdleAndGuestOnce(t *testing.T) {
	got := cpuTimes("cpu  10 0 10 60 20 0 0 0 10 0\ncpu7 10 0 10 60 20 0 0 0 10 0\nintr 5 1\n")
	if len(got) != 2 || got[1] != (ticks{7, 20, 100}) {
		t.Fatalf("got %v, want CPU 7 busy 20 of 100", got)
	}
}

func TestPartitionsAreNotCountedTwice(t *testing.T) {
	for name, want := range map[string]bool{"nvme0n1": true, "nvme0n1p1": false, "sda": true, "sda1": false, "zram0": false, "dm-0": false} {
		if wholeDisk.MatchString(name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
}
