package web

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

// containerGroup is a compose project, a k3d cluster, or the containers that belong to neither.
type containerGroup struct {
	Project                  string
	Cluster                  string
	Items                    []containerRow
	Count                    int
	Label, StartURL, StopURL string
	Grouped                  bool
	Active                   int // how many of them run

	Startable bool // at least one of them
}

// groupContainers splits items, which the service sorts by group. A cluster wins over a project.
func groupContainers(items []app.Container) []containerGroup {
	var groups []containerGroup

	for _, c := range items {
		project := c.Project
		if c.Cluster != "" {
			project = ""
		}

		if n := len(groups); n == 0 || groups[n-1].Project != project || groups[n-1].Cluster != c.Cluster {
			groups = append(groups, containerGroup{Project: project, Cluster: c.Cluster})
		}

		group := &groups[len(groups)-1]
		group.Items = append(group.Items, containerView(c))

		if c.Active() {
			group.Active++
		}

		group.Startable = group.Startable || c.Startable()
	}

	for i := range groups {
		g := &groups[i]
		g.Count = len(g.Items)
		g.Label = g.Cluster
		if g.Cluster == "k3d" {
			g.Label = "Shared by clusters"
		}
		g.Grouped = g.Cluster != "" || g.Project != ""
		action := func(a string) string {
			return link("/containers/act-group", "project", g.Project, "cluster", g.Cluster, "action", a)
		}
		g.StartURL, g.StopURL = action("start"), action("stop")
	}
	return groups
}

type containerRow struct {
	app.Container
	Ports                                                             []string
	FilterState                                                       string
	CanRemove, Running                                                bool
	Badge, SizeURL, LogsURL, StartURL, StopURL, RestartURL, RemoveURL string
}

func containerView(c app.Container) containerRow {
	action := func(a string) string { return link("/containers/act", "id", c.ID, "action", a) }
	state := "inactive"
	if c.Active() {
		state = "active"
	}
	return containerRow{FilterState: state,
		Container: c, Ports: formatPorts(c.Ports), CanRemove: c.Blocked == "", Running: c.Active(), Badge: badge(c.State),
		SizeURL: link("/size", "kind", "container", "id", c.ID), LogsURL: link("/containers/logs", "id", c.ID),
		StartURL: action("start"), StopURL: action("stop"), RestartURL: action("restart"),
		RemoveURL: link("/containers/remove", "id", c.ID),
	}
}

type containerList struct {
	Groups    []containerGroup
	Removable bool
	Summary   string
}

func buildContainers(items []app.Container) containerList {
	var removable bool
	active := 0
	for _, c := range items {
		if c.Active() {
			active++
		}
		if c.Blocked == "" {
			removable = true
		}
	}
	return containerList{Groups: groupContainers(items), Removable: removable, Summary: fmt.Sprintf("%d active · %d inactive", active, len(items)-active)}
}

type resourceList struct {
	Summary   string
	Items     []resourceRow
	Removable bool
}
type resourceRow struct {
	ID, Name, DisplayName, Project, ClusterLabel, Users, Blocked     string
	Tags                                                             []string
	CanRemove, Unused                                                bool
	Timestamp, Size                                                  int64
	CreatedText, SizeText, FreedText, TagWarning, RemoveURL, SizeURL string
}

func (r resourceRow) FilterState() string {
	if r.Unused {
		return "unused"
	}
	return "used"
}

func clusterLabel(name string) string {
	if name == "" || name == "k3d" {
		return name
	}
	return "k3d · " + name
}

func buildImages(items []app.Image) resourceList {
	v := resourceList{Summary: ui.Plural(len(items), "image")}
	for _, i := range items {
		row := resourceRow{ID: i.ID, Name: i.Name(), Tags: i.Tags, CanRemove: i.Blocked == "", Blocked: blockMessage(i.Blocked, i.Cluster, i.UsedBy), ClusterLabel: clusterLabel(i.Cluster),
			Users: strings.Join(i.UsedBy, ", "), Unused: len(i.UsedBy) == 0,
			Timestamp: i.Created.Unix(), CreatedText: ui.Time(i.Created), Size: i.Size, SizeText: ui.Size(i.Size), FreedText: ui.Size(i.Freed),
			RemoveURL: link("/images/remove", "id", i.ID)}
		if len(i.Tags) > 1 {
			row.TagWarning = "Removes all its tags: " + strings.Join(i.Tags, ", ") + ". "
		}
		v.Removable = v.Removable || row.CanRemove
		v.Items = append(v.Items, row)
	}
	return v
}

func buildVolumes(items []app.Volume) resourceList {
	v := resourceList{Summary: ui.Plural(len(items), "volume")}
	for _, i := range items {
		row := resourceRow{Name: i.Name, DisplayName: anonName(i.Name), Project: i.Project, CanRemove: i.Blocked == "", Blocked: blockMessage(i.Blocked, i.Cluster, i.UsedBy), ClusterLabel: clusterLabel(i.Cluster),
			Users: strings.Join(i.UsedBy, ", "), Unused: len(i.UsedBy) == 0,
			Timestamp: i.Created.Unix(), CreatedText: ui.Time(i.Created),
			SizeURL: link("/size", "kind", "volume", "id", i.Name), RemoveURL: link("/volumes/remove", "id", i.Name)}
		v.Removable = v.Removable || row.CanRemove
		v.Items = append(v.Items, row)
	}
	return v
}

// badge returns the colour of a container state.
func badge(state string) string {
	switch state {
	case "running":
		return "ok"
	case "paused", "restarting", "removing":
		return "warn"
	case "dead":
		return "bad"
	}

	return "off"
}

// anonName shortens the name Docker gives to unnamed volumes, 64 hexadecimal digits.
func anonName(name string) string {
	if len(name) == 64 && strings.Trim(name, "0123456789abcdef") == "" {
		return name[:12] + "… (unnamed)"
	}

	return name
}

// Collapse identical bindings on multiple IP addresses for the compact table.
func formatPorts(ports []app.Port) []string {
	list := slices.Clone(ports)
	slices.SortStableFunc(list, func(a, b app.Port) int {
		return cmp.Or(cmp.Compare(a.PublicPort, b.PublicPort), cmp.Compare(a.PrivatePort, b.PrivatePort))
	})
	var result []string
	for _, p := range list {
		if p.PublicPort == 0 {
			continue
		}
		text := fmt.Sprintf("%d → %d", p.PublicPort, p.PrivatePort)
		if p.Type != "tcp" {
			text += "/" + p.Type
		}
		if !slices.Contains(result, text) {
			result = append(result, text)
		}
	}
	return result
}

func blockMessage(block app.RemovalBlock, cluster string, usedBy []string) string {
	switch block {
	case app.BlockRunning:
		return "it is running. Stop it first."
	case app.BlockInUse:
		return "it is used by " + strings.Join(usedBy, ", ")
	case app.BlockCluster:
		if cluster == "k3d" {
			return "it belongs to k3d"
		}
		return fmt.Sprintf("it belongs to the k3d cluster %q", cluster)
	}
	return ""
}

// Colours and cursor movements in terminal output.
var escapes = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

type logsView struct {
	Container            app.Container
	Text, Badge, LogsURL string
}

func buildLogs(c app.Container, text string) logsView {
	text = escapes.ReplaceAllString(strings.ToValidUTF8(text, "�"), "")
	return logsView{Container: c, Text: strings.ReplaceAll(text, "\r", ""), Badge: badge(c.State), LogsURL: link("/containers/logs", "id", c.ID)}
}

type sizeView struct {
	Size     int64
	Known    bool
	SizeText string
}

func buildSize(size int64, known bool) sizeView {
	return sizeView{Size: size, Known: known, SizeText: ui.Size(size)}
}
