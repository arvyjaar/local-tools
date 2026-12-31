package web

import (
	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

type macView struct {
	MemoryTone, DiskTone string
	app.MacUsage
	Critical, Low                                   bool
	MemoryUsedText, MemoryTotalText, MemoryLeftText string
	DiskUsedText, DiskTotalText, DiskFreeText       string
	MemoryPercent, DiskPercent                      int
	DiskUsed                                        int64
}

func buildMac(usage app.MacUsage) macView {
	v := macView{
		MacUsage: usage, Critical: usage.Pressure >= 4, Low: usage.Pressure >= 2,
		MemoryUsedText: ui.Size(usage.MemoryUsed), MemoryTotalText: ui.Size(usage.MemoryTotal),
		MemoryLeftText: ui.Size(usage.MemoryLeft()), MemoryPercent: usage.MemoryPercent(),
		DiskUsed: usage.DiskUsed(), DiskPercent: usage.DiskPercent(),
		DiskUsedText: ui.Size(usage.DiskUsed()), DiskTotalText: ui.Size(usage.DiskTotal), DiskFreeText: ui.Size(usage.DiskFree),
	}
	if v.Critical {
		v.MemoryTone = "critical"
	} else if v.Low {
		v.MemoryTone = "warning"
	}
	if v.DiskPercent >= 95 {
		v.DiskTone = "critical"
	} else if v.DiskPercent >= 85 {
		v.DiskTone = "warning"
	}
	return v
}
