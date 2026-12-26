package httpapi

import (
	"log/slog"
	"net/http"

	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
)

func handleGetTechTree(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		tree, err := world.GetTechTree(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, tree)
	}
}

func handleResearchTech(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		techID := chi.URLParam(r, "id")
		resp, err := world.ResearchTech(r.Context(), playerID, techID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func handleCancelTechResearch(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		resp, err := world.CancelTechResearch(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
