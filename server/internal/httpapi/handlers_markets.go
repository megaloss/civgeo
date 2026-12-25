package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"

	"civ-server/internal/service"
	"github.com/go-chi/chi/v5"
)

type createMarketListingRequest struct {
	Resource       string `json:"resource"`
	Qty            int    `json:"qty"`
	PriceCoins     int    `json:"price_coins"`
	FindingClaimID string `json:"finding_claim_id"`
}

type npcTradeRequest struct {
	Resource string `json:"resource"`
	Batches  int    `json:"batches"`
}

func handleGetMarket(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "structure_id")
		res, err := svc.GetMarket(r.Context(), playerID, structureID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCreateMarketListing(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "structure_id")
		var req createMarketListingRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		var res service.CreateListingResponse
		var err error
		if req.Resource == "relic" {
			res, err = svc.CreateRelicListing(r.Context(), playerID, structureID, req.FindingClaimID, req.PriceCoins)
		} else {
			res, err = svc.CreateListing(r.Context(), playerID, structureID, req.Resource, req.Qty, req.PriceCoins)
		}
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusCreated, res)
	}
}

func handleBuyMarketListing(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "structure_id")
		listingID, err := strconv.ParseInt(chi.URLParam(r, "listing_id"), 10, 64)
		if err != nil || listingID <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_listing_id", "listing_id must be a positive integer")
			return
		}
		res, err := svc.BuyListing(r.Context(), playerID, structureID, listingID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCancelMarketListing(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "structure_id")
		listingID, err := strconv.ParseInt(chi.URLParam(r, "listing_id"), 10, 64)
		if err != nil || listingID <= 0 {
			writeError(w, http.StatusBadRequest, "invalid_listing_id", "listing_id must be a positive integer")
			return
		}
		res, err := svc.CancelListing(r.Context(), playerID, structureID, listingID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleCollectMarketTax(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "structure_id")
		res, err := svc.CollectTax(r.Context(), playerID, structureID)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleNPCSell(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "structure_id")
		var req npcTradeRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.NPCSell(r.Context(), playerID, structureID, req.Resource, req.Batches)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}

func handleNPCBuy(svc *service.MarketService, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		playerID, ok := mustPlayerID(w, r)
		if !ok {
			return
		}
		structureID := chi.URLParam(r, "structure_id")
		var req npcTradeRequest
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
			return
		}
		res, err := svc.NPCBuy(r.Context(), playerID, structureID, req.Resource, req.Batches)
		if err != nil {
			writeServiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	}
}
