package httpapi

import (
	"log/slog"
	"net/http"

	"civ-server/internal/service"
)

type slotRelicRequest struct {
	SlotIndex      int    `json:"slot_index"`
	FindingClaimID string `json:"finding_claim_id"`
}

type placeHomeRequest struct {
	H3Index string `json:"h3_index"`
}

func handlePlaceHome(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req placeHomeRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.PlaceHome(r.Context(), playerID, req.H3Index)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusCreated, res)
	}
}

func handleUpgradeHome(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.UpgradeHome(r.Context(), playerID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleSlotRelic(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req slotRelicRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.SlotRelic(r.Context(), playerID, req.SlotIndex, req.FindingClaimID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
