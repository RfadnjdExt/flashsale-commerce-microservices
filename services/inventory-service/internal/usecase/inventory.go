package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"time"

	"flashsale/services/inventory-service/internal/domain"
)

var ErrInvalidRequest = errors.New("order_id, user_id, dan flash_sale_id wajib diisi")

type Inventory struct {
	Sales domain.SaleRepository
	Stock domain.StockStore
	TTL   time.Duration // batas waktu pembayaran
}

func (u Inventory) WarmUp(ctx context.Context, saleID string) (bool, error) {
	s, err := u.Sales.Get(ctx, saleID)
	if err != nil {
		return false, err
	}
	return u.Stock.Load(ctx, s)
}

func (u Inventory) Reserve(ctx context.Context, r domain.ReserveRequest) ([]byte, error) {
	if r.OrderID == "" || r.UserID == "" || r.FlashSaleID == "" {
		return nil, ErrInvalidRequest
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, err
	}
	return u.Stock.Reserve(ctx, r, hex.EncodeToString(id), time.Now().Add(u.TTL).UTC())
}
