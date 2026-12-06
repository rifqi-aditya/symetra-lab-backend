package packaging

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// PackagingItem represents raw materials used for product and shipping packaging.
type PackagingItem struct {
	id            uuid.UUID
	userID        uuid.UUID
	name          string
	unitType      string
	unitCost      float64
	stockQuantity float64
	createdAt     time.Time
	updatedAt     time.Time
}

func NewPackagingItem(
	userID uuid.UUID,
	name, unitType string,
	unitCost, stockQuantity float64,
) (*PackagingItem, error) {
	if userID == uuid.Nil {
		return nil, ErrUserIDRequired
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return nil, ErrInvalidQuantity
	}
	uType := strings.TrimSpace(unitType)
	if uType == "" {
		uType = "PCS"
	}

	now := time.Now()
	return &PackagingItem{
		id:            uuid.New(),
		userID:        userID,
		name:          cleanName,
		unitType:      uType,
		unitCost:      unitCost,
		stockQuantity: stockQuantity,
		createdAt:     now,
		updatedAt:     now,
	}, nil
}

func ReconstructPackagingItem(
	id, userID uuid.UUID,
	name, unitType string,
	unitCost, stockQuantity float64,
	createdAt, updatedAt time.Time,
) *PackagingItem {
	return &PackagingItem{
		id:            id,
		userID:        userID,
		name:          name,
		unitType:      unitType,
		unitCost:      unitCost,
		stockQuantity: stockQuantity,
		createdAt:     createdAt,
		updatedAt:     updatedAt,
	}
}

func (p *PackagingItem) ID() uuid.UUID             { return p.id }
func (p *PackagingItem) UserID() uuid.UUID         { return p.userID }
func (p *PackagingItem) Name() string              { return p.name }
func (p *PackagingItem) UnitType() string          { return p.unitType }
func (p *PackagingItem) UnitCost() float64         { return p.unitCost }
func (p *PackagingItem) StockQuantity() float64    { return p.stockQuantity }
func (p *PackagingItem) CreatedAt() time.Time      { return p.createdAt }
func (p *PackagingItem) UpdatedAt() time.Time      { return p.updatedAt }

// Backward compatibility stubs
func (p *PackagingItem) Category() string          { return "OTHER" }
func (p *PackagingItem) PurchasePrice() float64    { return p.unitCost }
func (p *PackagingItem) PurchaseQuantity() float64 { return 1.0 }
func (p *PackagingItem) CalculateUnitCost() float64 { return p.unitCost }

func (p *PackagingItem) Update(name, unitType string, unitCost, stockQuantity float64) error {
	cleanName := strings.TrimSpace(name)
	if cleanName != "" {
		p.name = cleanName
	}
	if unitType != "" {
		p.unitType = strings.TrimSpace(unitType)
	}
	if unitCost >= 0 {
		p.unitCost = unitCost
	}
	if stockQuantity >= 0 {
		p.stockQuantity = stockQuantity
	}
	p.updatedAt = time.Now()
	return nil
}