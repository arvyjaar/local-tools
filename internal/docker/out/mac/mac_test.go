package mac

import (
	"runtime"
	"testing"
)

func TestParseCPU(t *testing.T) {
	out := "      cpu    load average\n us sy id   1m   5m   15m\n 15  6 78  1.28 1.60 1.95\n 10  3 86  1.26 1.59 1.95\n"
	if got, err := parseCPU(out); err != nil || got != 14 {
		t.Errorf("got %d, %v; want the last sample, 14", got, err)
	}

	if _, err := parseCPU(""); err == nil {
		t.Error("no output: want an error")
	}
}

func TestParseMemoryUsed(t *testing.T) {
	out := `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                                    22655.
Pages wired down:                                200.
Pages purgeable:                                  50.
"Translation faults":                      248969072.
File-backed pages:                            368082.
Anonymous pages:                                1000.
Pages stored in compressor:                   880444.
Pages occupied by compressor:                    300.
`
	if got, err := parseMemoryUsed(out); err != nil || got != 1450*16384 {
		t.Errorf("got %d, %v; want %d", got, err, 1450*16384)
	}

	for _, bad := range []string{"", "(page size of 16384 bytes)\nPages free: 1.\n"} {
		if _, err := parseMemoryUsed(bad); err == nil {
			t.Errorf("%q: want an error", bad)
		}
	}
}

func TestPercent(t *testing.T) {
	u := Usage{MemoryUsed: 25 << 30, MemoryTotal: 32 << 30, DiskFree: 2, DiskTotal: 3}
	if m, d := u.MemoryPercent(), u.DiskPercent(); m != 78 || d != 33 {
		t.Errorf("memory %d%%, disk %d%%; want 78 and 33", m, d)
	}

	if got := (Usage{}).MemoryPercent(); got != 0 {
		t.Errorf("nothing known: %d%%", got)
	}
}

func TestRead(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs macOS")
	}

	u, err := Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if u.MemoryUsed <= 0 || u.MemoryLeft() <= 0 || u.DiskFree <= 0 || u.DiskUsed() <= 0 || u.Pressure < PressureNormal {
		t.Errorf("implausible: %+v", u)
	}
}
