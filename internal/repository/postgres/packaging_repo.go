package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"symetra-lab-backend-v2/internal/domain/packaging"
)

type packagingItemGORM struct {
	ID            uuid.UUID `gorm:"column:id;primaryKey;type:uuid"`
	UserID        uuid.UUID `gorm:"column:user_id;type:uuid"`
	Name          string    `gorm:"column:name"`
	UnitType      string    `gorm:"column:unit_type"`
	UnitCost      float64   `gorm:"column:unit_cost"`
	StockQuantity float64   `gorm:"column:stock_quantity"`
	CreatedAt     time.Time `gorm:"column:created_at"`
	UpdatedAt     time.Time `gorm:"column:updated_at"`
}

func (packagingItemGORM) TableName() string {
	return "packaging_items"
}

type PackagingRepository struct {
	db *gorm.DB
}

func NewPackagingRepository(db *gorm.DB) *PackagingRepository {
	return &PackagingRepository{db: db}
}

func mapPackagingItemGORMToDomain(p *packagingItemGORM) *packaging.PackagingItem {
	if p == nil {
		return nil
	}
	return packaging.ReconstructPackagingItem(
		p.ID,
		p.UserID,
		p.Name,
		p.UnitType,
		p.UnitCost,
		p.StockQuantity,
		p.CreatedAt,
		p.UpdatedAt,
	)
}

func (r *PackagingRepository) FindAll(ctx context.Context, userID uuid.UUID) ([]*packaging.PackagingItem, error) {
	var list []packagingItemGORM
	err := r.db.WithContext(ctx).Order("name ASC").Find(&list).Error
	if err != nil {
		return nil, err
	}
	res := make([]*packaging.PackagingItem, len(list))
	for i, p := range list {
		pCopy := p
		res[i] = mapPackagingItemGORMToDomain(&pCopy)
	}
	return res, nil
}

func (r *PackagingRepository) FindByID(ctx context.Context, userID, id uuid.UUID) (*packaging.PackagingItem, error) {
	var p packagingItemGORM
	err := r.db.WithContext(ctx).Where("id = ?", id).First(&p).Error
	if err != nil {
		return nil, err
	}
	return mapPackagingItemGORMToDomain(&p), nil
}

func (r *PackagingRepository) Create(ctx context.Context, p *packaging.PackagingItem) error {
	m := packagingItemGORM{
		ID:            p.ID(),
		UserID:        p.UserID(),
		Name:          p.Name(),
		UnitType:      p.UnitType(),
		UnitCost:      p.UnitCost(),
		StockQuantity: p.StockQuantity(),
		CreatedAt:     p.CreatedAt(),
		UpdatedAt:     p.UpdatedAt(),
	}
	return r.db.WithContext(ctx).Create(&m).Error
}

func (r *PackagingRepository) Update(ctx context.Context, p *packaging.PackagingItem) error {
	return r.db.WithContext(ctx).Model(&packagingItemGORM{}).
		Where("id = ?", p.ID()).
		Updates(map[string]interface{}{
			"name":           p.Name(),
			"unit_type":      p.UnitType(),
			"unit_cost":      p.UnitCost(),
			"stock_quantity": p.StockQuantity(),
			"updated_at":     p.UpdatedAt(),
		}).Error
}

func (r *PackagingRepository) Delete(ctx context.Context, userID, id uuid.UUID, force bool) error {
	if !force {
		var productUsage int64
		r.db.WithContext(ctx).Table("product_packaging_items").Where("packaging_item_id = ?", id).Count(&productUsage)
		if productUsage > 0 {
			return fmt.Errorf("packaging item sedang digunakan di %d produk", productUsage)
		}
	}
	return r.db.WithContext(ctx).Where("id = ?", id).Delete(&packagingItemGORM{}).Error
}