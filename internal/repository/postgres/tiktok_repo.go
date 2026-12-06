package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"symetra-lab-backend-v2/internal/domain/tiktok"
)

const marketplacePlatformTokopedia = "TOKOPEDIA"

type marketplaceShopGORM struct {
	ID                    uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	Platform              string    `gorm:"column:platform;not null"`
	ExternalShopID        string    `gorm:"column:external_shop_id;not null"`
	ShopName              string    `gorm:"column:shop_name"`
	Region                string    `gorm:"column:region"`
	AccessToken           string    `gorm:"column:access_token;not null"`
	RefreshToken          string    `gorm:"column:refresh_token;not null"`
	AccessTokenExpiresAt  time.Time `gorm:"column:access_token_expires_at"`
	RefreshTokenExpiresAt time.Time `gorm:"column:refresh_token_expires_at"`
	Metadata              string    `gorm:"column:metadata;type:jsonb"`
	CreatedAt             time.Time `gorm:"column:created_at"`
	UpdatedAt             time.Time `gorm:"column:updated_at"`
}

func (marketplaceShopGORM) TableName() string { return "marketplace_shops" }

type tiktokShopMetadata struct {
	ShopCipher string `json:"shop_cipher,omitempty"`
	OpenID     string `json:"open_id,omitempty"`
	SellerType string `json:"seller_type,omitempty"`
}

type TikTokRepository struct {
	db *gorm.DB
}

func NewTikTokRepository(db *gorm.DB) *TikTokRepository {
	return &TikTokRepository{db: db}
}

func mapMarketplaceShopToTikTokDomain(s *marketplaceShopGORM) *tiktok.TikTokShop {
	var meta tiktokShopMetadata
	if s.Metadata != "" {
		_ = json.Unmarshal([]byte(s.Metadata), &meta)
	}
	return tiktok.ReconstructShop(
		s.ID, s.ExternalShopID, meta.ShopCipher, s.ShopName, s.Region, meta.SellerType, meta.OpenID,
		s.AccessToken, s.RefreshToken, s.AccessTokenExpiresAt, s.RefreshTokenExpiresAt,
		s.CreatedAt, s.UpdatedAt,
	)
}

func (r *TikTokRepository) FindShop(ctx context.Context, shopID string) (*tiktok.TikTokShop, error) {
	var s marketplaceShopGORM
	if err := r.db.WithContext(ctx).
		Where("platform = ? AND external_shop_id = ?", marketplacePlatformTokopedia, shopID).
		First(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, tiktok.ErrShopNotFound
		}
		return nil, err
	}
	return mapMarketplaceShopToTikTokDomain(&s), nil
}

func (r *TikTokRepository) FindDefaultShop(ctx context.Context) (*tiktok.TikTokShop, error) {
	var s marketplaceShopGORM
	if err := r.db.WithContext(ctx).
		Where("platform = ?", marketplacePlatformTokopedia).
		Order("id ASC").
		First(&s).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, tiktok.ErrShopNotFound
		}
		return nil, err
	}
	return mapMarketplaceShopToTikTokDomain(&s), nil
}

func (r *TikTokRepository) FindAllShops(ctx context.Context) ([]*tiktok.TikTokShop, error) {
	var list []marketplaceShopGORM
	if err := r.db.WithContext(ctx).
		Where("platform = ?", marketplacePlatformTokopedia).
		Order("id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}
	out := make([]*tiktok.TikTokShop, len(list))
	for i := range list {
		out[i] = mapMarketplaceShopToTikTokDomain(&list[i])
	}
	return out, nil
}

// SaveShop melakukan upsert berdasarkan (platform, external_shop_id).
func (r *TikTokRepository) SaveShop(ctx context.Context, s *tiktok.TikTokShop) error {
	metaBytes, err := json.Marshal(tiktokShopMetadata{
		ShopCipher: s.ShopCipher(),
		OpenID:     s.OpenID(),
		SellerType: s.SellerType(),
	})
	if err != nil {
		return err
	}

	now := time.Now()
	record := marketplaceShopGORM{
		Platform:              marketplacePlatformTokopedia,
		ExternalShopID:        s.ShopID(),
		ShopName:              s.ShopName(),
		Region:                s.Region(),
		AccessToken:           s.AccessToken(),
		RefreshToken:          s.RefreshToken(),
		AccessTokenExpiresAt:  s.AccessTokenExpiresAt(),
		RefreshTokenExpiresAt: s.RefreshTokenExpiresAt(),
		Metadata:              string(metaBytes),
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "platform"}, {Name: "external_shop_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"shop_name", "region", "access_token", "refresh_token",
			"access_token_expires_at", "refresh_token_expires_at",
			"metadata", "updated_at",
		}),
	}).Create(&record).Error
}
