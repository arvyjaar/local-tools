package web

import (
	"fmt"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

type versionDetail struct{ Label, Value string }

type machineView struct {
	Machine                         app.Machine
	Size, Configured, Action, Stops string
	Idle                            bool
	Versions                        []versionDetail
	Problem                         string // why there is no Machine
}

type machineUpdate struct {
	machineView

	DockerRunning bool
}

func buildMachine(m app.Machine, problem string) machineView {
	size := func(cpus int, memory, disk int64) string {
		return fmt.Sprintf("%d CPUs, %s memory, %s disk", cpus, ui.Size(memory), ui.Size(disk))
	}
	v := machineView{Machine: m, Problem: problem, Idle: m.Doing == "",
		Size:       size(m.Size.CPUs, m.Size.Memory, m.Size.Disk),
		Configured: size(m.Configured.CPUs, m.Configured.Memory, m.Configured.Disk)}
	if v.Idle && problem == "" {
		v.Versions = []versionDetail{{"Colima", m.ColimaVersion}}
		if m.Running {
			d := m.Docker
			v.Versions = append(v.Versions, versionDetail{"Docker Engine", d.Version}, versionDetail{"API in use", d.APIInUse})
			if d.MinAPIVersion != "" && d.APIVersion != "" {
				v.Versions = append(v.Versions, versionDetail{"Supported APIs", d.MinAPIVersion + "–" + d.APIVersion})
			}
			if d.OS != "" && d.Arch != "" {
				v.Versions = append(v.Versions, versionDetail{"Platform", d.OS + "/" + d.Arch})
			}
		}
		for i, detail := range v.Versions {
			if detail.Value == "" {
				v.Versions[i].Value = "Unavailable"
			}
		}
	}
	v.Action = map[string]string{"start": "Starting", "stop": "Stopping", "restart": "Restarting"}[m.Doing]
	switch {
	case m.Unknown:
		v.Stops = "Docker does not answer, so it is unknown which containers run. All of them will stop."
	case m.Active > 0:
		v.Stops = ui.Plural(m.Active, "running container") + " will stop"
		if len(m.Clusters) > 0 {
			v.Stops += ", including the k3d " + clusterNames(m.Clusters)
		}
		v.Stops += "."
	default:
		v.Stops = "No containers are running."
	}
	return v
}

type usageView struct {
	app.MachineUsage
	Memory, Disk string
}

func buildUsage(usage app.MachineUsage) usageView {
	return usageView{usage, ui.Size(usage.MemoryUsed) + " of " + ui.Size(usage.MemoryTotal), ui.Size(usage.DiskUsed) + " of " + ui.Size(usage.DiskTotal)}
}
