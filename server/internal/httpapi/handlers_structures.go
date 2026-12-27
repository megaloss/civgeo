package httpapi

import (
	"log/slog"
	"net/http"

	"civ-server/internal/domain"
	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
)

type createStructureRequest struct {
	H3Index string `json:"h3_index"`
	Kind    string `json:"kind"`
}

type contributeStructureRequest struct {
	Resources domain.Resources `json:"resources"`
}

type depositFoodRequest struct {
	Amount int `json:"amount"`
}

type warehouseTransferRequest struct {
	Resources domain.Resources `json:"resources"`
}

type contributeUpgradeRequest struct {
	Resources domain.Resources `json:"resources"`
	Coins     int              `json:"coins"`
}

func handleStartStructureUpgrade(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.StartStructureUpgrade(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleContributeStructureUpgrade(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req contributeUpgradeRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.ContributeUpgrade(r.Context(), playerID, chi.URLParam(r, "id"), req.Resources, req.Coins)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCancelStructureUpgrade(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.CancelStructureUpgrade(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleDepositWarehouse(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req warehouseTransferRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.DepositWarehouse(r.Context(), playerID, chi.URLParam(r, "id"), req.Resources)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleWithdrawWarehouse(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req warehouseTransferRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.WithdrawWarehouse(r.Context(), playerID, chi.URLParam(r, "id"), req.Resources)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

type relocateStructureRequest struct {
	NewH3Index string `json:"new_h3_index"`
}

func handleCancelBlueprint(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.CancelBlueprint(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleDemolishStructure(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.DemolishStructure(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handlePutStructureForSale(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.PutStructureForSale(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCancelStructureSale(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.CancelStructureSale(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleBuyStructure(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.BuyStructure(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleRelocateStructure(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req relocateStructureRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.RelocateStructure(r.Context(), playerID, chi.URLParam(r, "id"), req.NewH3Index)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCreateStructure(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req createStructureRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.Create(r.Context(), playerID, req.H3Index, req.Kind)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusCreated, res)
	}
}

func handleContributeStructure(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "id")
		var req contributeStructureRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.Contribute(r.Context(), playerID, structureID, req.Resources)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleHarvestFarm(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "id")
		res, err := svc.HarvestFarm(r.Context(), playerID, structureID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleDepositFood(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "id")
		var req depositFoodRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.DepositFood(r.Context(), playerID, structureID, req.Amount)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleUpgradeStructure(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.UpgradeStructure(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCollectStructure(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		res, err := svc.CollectStructureOutput(r.Context(), playerID, chi.URLParam(r, "id"))
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

type refuelPowerPlantRequest struct {
	Wood int `json:"wood"`
	Coal int `json:"coal"`
}

func handleRefuelPowerPlant(svc *service.StructureService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		var req refuelPowerPlantRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.RefuelPowerPlant(r.Context(), playerID, chi.URLParam(r, "id"), req.Wood, req.Coal)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
