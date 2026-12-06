package dto

import (
	"time"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/internal/domain/packaging"
)

type CreatePackagingItemRequest struct {
	Name             string  `json:"name"`
	Category         string  `json:"category,omitempty"`
	UnitType         string  `json:"unit_type"`
	UnitCost         float64 `json:"unit_cost"`
	PurchasePrice    float64 `json:"purchase_price,omitempty"`
	PurchaseQuantity float64 `json:"purchase_quantity,omitempty"`
	StockQuantity    float64 `json:"stock_quantity"`
}

type UpdatePackagingItemRequest struct {
	Name             *string  `json:"name"`
	Category         *string  `json:"category,omitempty"`
	UnitType         *string  `json:"unit_type"`
	UnitCost         *float64 `json:"unit_cost"`
	PurchasePrice    *float64 `json:"purchase_price,omitempty"`
	PurchaseQuantity *float64 `json:"purchase_quantity,omitempty"`
	StockQuantity    *float64 `json:"stock_quantity"`
}

type PackagingItemResponse struct {
	ID               uuid.UUID `json:"id"`
	UserID           uuid.UUID `json:"user_id"`
	Name             string    `json:"name"`
	Category         string    `json:"category"`
	UnitType         string    `json:"unit_type"`
	PurchasePrice    float64   `json:"purchase_price"`
	PurchaseQuantity float64   `json:"purchase_quantity"`
	UnitCost         float64   `json:"unit_cost"`
	StockQuantity    float64   `json:"stock_quantity"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func ToPackagingItemResponse(p *packaging.PackagingItem) PackagingItemResponse {
	return PackagingItemResponse{
		ID:               p.ID(),
		UserID:           p.UserID(),
		Name:             p.Name(),
		Category:         p.Category(),
		UnitType:         p.UnitType(),
		PurchasePrice:    p.PurchasePrice(),
		PurchaseQuantity: p.PurchaseQuantity(),
		UnitCost:         p.UnitCost(),
		StockQuantity:    p.StockQuantity(),
		CreatedAt:        p.CreatedAt(),
		UpdatedAt:        p.UpdatedAt(),
	}
}