package usecase

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"flashsale/services/order-service/internal/domain"
)

var ErrInvalidRequest = errors.New("X-User-ID, Idempotency-Key, flash_sale_id wajib diisi, quantity harus 1")

// OrderID diturunkan dari request, sehingga retry menghasilkan ID yang sama
// tanpa perlu menyentuh database di jalur checkout.
func OrderID(userID, saleID, idempotencyKey string) string {
	h := sha256.Sum256([]byte(userID + "\x00" + saleID + "\x00" + idempotencyKey))
	h[6] = h[6]&0x0f | 0x80 // UUID versi 8
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

type Orders struct {
	Inventory domain.Reserver
	Repo      domain.OrderRepository
}

func (u Orders) Checkout(ctx context.Context, userID, key, saleID string, qty int) (domain.Order, error) {
	if userID == "" || len(userID) > 64 || key == "" || len(key) > 128 || saleID == "" || len(saleID) > 64 || qty != 1 {
		return domain.Order{}, ErrInvalidRequest
	}
	return u.Inventory.Reserve(ctx, OrderID(userID, saleID, key), userID, saleID)
}

func (u Orders) Get(ctx context.Context, orderID, userID string) (domain.Order, error) {
	return u.Repo.Get(ctx, orderID, userID)
}

// Pay mensimulasikan hasil dari payment gateway.
func (u Orders) Pay(ctx context.Context, orderID, userID string, success bool) (domain.Order, error) {
	var changed bool
	var err error
	if success {
		changed, err = u.Repo.Pay(ctx, orderID, userID)
	} else {
		changed, err = u.Repo.Cancel(ctx, orderID, userID)
	}
	if err != nil {
		return domain.Order{}, err
	}
	o, err := u.Repo.Get(ctx, orderID, userID)
	if err != nil {
		return o, err
	}
	want := domain.Cancelled
	if success {
		want = domain.Paid
	}
	if !changed && o.Status != want { // permintaan ulang dianggap berhasil
		return o, domain.ErrNotPayable
	}
	return o, nil
}
