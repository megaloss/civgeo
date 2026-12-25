package httpapi

import (
	"log/slog"
	"net/http"

	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
)

func handleStartHarvestFestival(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := world.StartHarvestFestival(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleSynthesizeRelic(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := world.SynthesizeRelic(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleListWonders(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := world.ListFactionWonders(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleContributeWonder(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req service.ContributeFactionWonderRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := world.ContributeFactionWonder(r.Context(), playerID, chi.URLParam(r, "slug"), req)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleHallOfFame(world *service.WorldService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		res, err := world.GetHallOfFame(r.Context())
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleBrowseMarkets(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.BrowseMarkets(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
