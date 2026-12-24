package httpapi

import (
	"log/slog"
	"net/http"

	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
)

func handleSocialHub(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := world.GetSocialHub(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleClaimWanderingSpawn(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := world.ClaimWanderingSpawn(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleClaimDailyContract(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := world.ClaimDailyContract(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleContributeWeeklyProject(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req service.ContributeProjectRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := world.ContributeWeeklyProject(r.Context(), playerID, req)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
