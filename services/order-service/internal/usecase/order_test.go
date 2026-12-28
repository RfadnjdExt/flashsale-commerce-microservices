package usecase

import "testing"

func TestOrderIDStableAndDistinct(t *testing.T) {
	a := OrderID("u1", "s", "k")
	if a != OrderID("u1", "s", "k") || len(a) != 36 {
		t.Fatal("harus stabil dan berbentuk UUID: " + a)
	}
	if a == OrderID("u2", "s", "k") || a == OrderID("u1", "s2", "k") || a == OrderID("u1", "s", "k2") {
		t.Fatal("harus berbeda")
	}
}
