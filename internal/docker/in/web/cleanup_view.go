package web

import (
	"strings"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

type cleanupView struct {
	Groups                     []cleanupGroup
	BuildCache                 int64
	CacheSize, Total, Clusters string
	HasItems                   bool
}

type cleanupGroup struct {
	Kind               app.Kind
	Title, Hint, Total string
	Ticked             bool
	Count              int
	Items              []cleanupItem
}

type cleanupItem struct {
	ID, Name, DisplayName, Detail, ToType, SizeText string
	Size                                            int64
}

func clusterNames(names []string) string {
	if len(names) == 0 {
		return ""
	}
	label := "cluster "
	if len(names) > 1 {
		label = "clusters "
	}
	return label + strings.Join(names, ", ")
}

func buildCleanup(p app.CleanupPreview) cleanupView {
	v := cleanupView{BuildCache: p.BuildCache, CacheSize: ui.Size(p.BuildCache), Clusters: clusterNames(p.Clusters)}
	available := p.BuildCache
	add := func(g cleanupGroup) {
		if len(g.Items) == 0 {
			return
		}
		var total int64
		for i := range g.Items {
			item := &g.Items[i]
			item.SizeText = ui.Size(item.Size)
			item.DisplayName = anonName(item.Name)
			total += item.Size
		}
		available += total
		g.Total = ui.Size(total)
		g.Count = len(g.Items)
		v.Groups = append(v.Groups, g)
	}
	stopped := cleanupGroup{Kind: app.KindContainer, Title: "Stopped containers", Hint: "Volumes are kept."}
	for _, c := range p.Stopped {
		stopped.Items = append(stopped.Items, cleanupItem{ID: c.ID, Name: c.Name, Detail: c.Image + " · " + c.Status, Size: c.Size})
	}
	add(stopped)
	images := func(items []app.Image, title, hint string, ticked bool) {
		g := cleanupGroup{Kind: app.KindImage, Title: title, Hint: hint, Ticked: ticked}
		for _, i := range items {
			g.Items = append(g.Items, cleanupItem{ID: i.ID, Name: i.Name(), Detail: "created " + i.Created.Format("2006-01-02"), Size: i.Freed})
		}
		add(g)
	}
	images(p.Untagged, "Untagged images", "Clear the build cache too to free shared layers.", true)
	images(p.Unused, "Unused images", "Docker downloads or builds these again when needed.", false)
	volumes := cleanupGroup{Kind: app.KindVolume, Title: "Unused volumes", Hint: "Deleted volume data cannot be recovered."}
	for i, item := range p.Volumes {
		volumes.Items = append(volumes.Items, cleanupItem{ID: item.Name, Name: item.Name, Detail: item.Project, Size: item.Size, ToType: app.VolumesToType(i + 1)})
	}
	add(volumes)
	v.HasItems = len(v.Groups) > 0 || p.BuildCache > 0
	v.Total = ui.Size(available)
	return v
}
