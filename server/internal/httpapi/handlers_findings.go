package httpapi

import (
	"log/slog"
	"net/http"

	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
)

func handleClaimFinding(svc *service.FindingService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		findingID := chi.URLParam(r, "id")
		res, err := svc.Claim(r.Context(), playerID, findingID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
