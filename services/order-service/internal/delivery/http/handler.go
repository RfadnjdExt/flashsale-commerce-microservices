package http

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"flashsale/services/order-service/internal/domain"
	"flashsale/services/order-service/internal/usecase"
)

func Register(mux *http.ServeMux, uc usecase.Orders) {
	mux.HandleFunc("POST /api/v1/checkout", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			FlashSaleID string `json:"flash_sale_id"`
			Quantity    int    `json:"quantity"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
			reply(w, http.StatusBadRequest, map[string]string{"error": "JSON tidak valid"})
			return
		}
		o, err := uc.Checkout(r.Context(), r.Header.Get("X-User-ID"), r.Header.Get("Idempotency-Key"), body.FlashSaleID, body.Quantity)
		if err != nil {
			fail(w, err)
			return
		}
		// 202: stok terkunci, order disimpan secara asinkron.
		reply(w, http.StatusAccepted, o)
	})

	mux.HandleFunc("POST /api/v1/orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Result string `json:"result"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
		if err != nil || (body.Result != "success" && body.Result != "failed") {
			reply(w, http.StatusBadRequest, map[string]string{"error": `result harus "success" atau "failed"`})
			return
		}
		o, err := uc.Pay(r.Context(), r.PathValue("id"), r.Header.Get("X-User-ID"), body.Result == "success")
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, http.StatusOK, o)
	})

	mux.HandleFunc("GET /api/v1/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		o, err := uc.Get(r.Context(), r.PathValue("id"), r.Header.Get("X-User-ID"))
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, http.StatusOK, o)
	})
}

func fail(w http.ResponseWriter, err error) {
	var rej domain.Rejection
	code, msg := http.StatusServiceUnavailable, "layanan sedang sibuk, coba lagi"
	switch {
	case errors.As(err, &rej):
		code, msg = rej.Code, rej.Message
	case errors.Is(err, usecase.ErrInvalidRequest):
		code, msg = http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrNotFound):
		code, msg = http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrNotPayable):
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
