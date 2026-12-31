package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"local-tools/internal/docker/app"
	"local-tools/internal/ui"
)

func (h *Handler) loadCleanup(ctx context.Context) (any, error) {
	p, err := h.app.Cleanup.Preview(ctx)
	return buildCleanup(p), err
}

func (h *Handler) cleanup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		ui.Fail(w, r, http.StatusBadRequest, "Invalid form.")

		return
	}

	result, err := h.app.Cleanup.Execute(r.Context(), app.Selection{
		Containers: r.PostForm[string(app.KindContainer)],
		Images:     r.PostForm[string(app.KindImage)],
		Volumes:    r.PostForm[string(app.KindVolume)],
		BuildCache: r.PostForm.Get("cache") != "",
	}, r.PostForm.Get("confirm"))
	if err != nil {
		h.fail(w, r, err)

		return
	}

	for _, failure := range result.Failed {
		h.log.Error().Ctx(r.Context()).
			Str("resource", failure.Name).
			Bool("build_cache", failure.BuildCache).
			Err(failure.Err).
			Msg("Docker cleanup failed")
	}
	level, message := cleanupMessage(result)
	ui.Notify(w, level, message)
	h.render(w, r, pageCleanup)
}

func cleanupMessage(r app.CleanupResult) (level, message string) {
	what := ui.Plural(r.Removed, "item")
	if r.Cache && r.Removed == 0 {
		what = "the build cache"
	} else if r.Cache {
		what += " and the build cache"
	}

	message = fmt.Sprintf("Removed %s, freed about %s.", what, ui.Size(r.Freed))

	if r.Skipped > 0 {
		message += fmt.Sprintf(" Skipped %d that cannot be removed anymore.", r.Skipped)
	}

	if len(r.Failed) > 0 {
		var names []string
		for _, failure := range r.Failed {
			name := failure.Name
			if failure.BuildCache {
				name = "build cache"
			}
			names = append(names, name)
		}
		return ui.LevelError, message + " Failed: " + strings.Join(names, ", ") + ". Check the Local Tools log."
	}

	return ui.LevelSuccess, message
}
