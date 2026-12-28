// Package inventory adalah klien HTTP ke Inventory Service.
package inventory

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"flashsale/services/order-service/internal/domain"
)

type Client struct {
	base string
	http *http.Client
}

func New(base string) *Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns, t.MaxIdleConnsPerHost = 512, 512
	t.IdleConnTimeout = 30 * time.Second // lebih pendek dari IdleTimeout server
	return &Client{base, &http.Client{Transport: t, Timeout: 5 * time.Second}}
}

func (c *Client) Reserve(ctx context.Context, orderID, userID, saleID string) (domain.Order, error) {
	var o domain.Order
	body, _ := json.Marshal(map[string]string{"order_id": orderID, "user_id": userID, "flash_sale_id": saleID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/internal/reservations", bytes.NewReader(body))
	if err != nil {
		return o, err
	}
	// Reserve idempoten per order_id, jadi Transport boleh mengulang bila koneksi lama putus.
	req.Header.Set("Idempotency-Key", orderID)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return o, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, res.Body) // agar koneksi dipakai ulang
		res.Body.Close()
	}()

	switch res.StatusCode {
	case http.StatusCreated:
		err = json.NewDecoder(res.Body).Decode(&o)
		o.Status = domain.PendingPayment
		return o, err
	case http.StatusBadRequest, http.StatusNotFound, http.StatusConflict:
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(res.Body).Decode(&e)
		return o, domain.Rejection{Code: res.StatusCode, Message: e.Error}
	default:
		return o, fmt.Errorf("inventory membalas %d", res.StatusCode)
	}
}
