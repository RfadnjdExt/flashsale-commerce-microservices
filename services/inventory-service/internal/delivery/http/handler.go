package http

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"flashsale/services/inventory-service/internal/domain"
	"flashsale/services/inventory-service/internal/usecase"
)

func Register(mux *http.ServeMux, uc usecase.Inventory, adminToken string) {
	mux.HandleFunc("POST /api/v1/flash-sales/{id}/warmup", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Admin-Token")), []byte(adminToken)) != 1 {
			reply(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		loaded, err := uc.WarmUp(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, http.StatusOK, map[string]bool{"loaded": loaded})
	})

	// Internal: tidak di-route oleh gateway.
	mux.HandleFunc("POST /internal/reservations", func(w http.ResponseWriter, r *http.Request) {
		var req domain.ReserveRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "JSON tidak valid"})
			return
		}
		event, err := uc.Reserve(r.Context(), req)
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, http.StatusCreated, json.RawMessage(event))
	})
}

func fail(w http.ResponseWriter, err error) {
	code, msg := http.StatusInternalServerError, "kesalahan internal"
	switch {
	case errors.Is(err, usecase.ErrInvalidRequest):
		code, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrSaleNotFound):
		code, msg = http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrSoldOut), errors.Is(err, domain.ErrAlreadyOwned), errors.Is(err, domain.ErrSaleInactive), errors.Is(err, domain.ErrCancelled):
		code, msg = http.StatusConflict, err.Error()
	default:
		slog.Error("request gagal", "err", err)
	}
	reply(w, code, map[string]string{"error": msg})
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
