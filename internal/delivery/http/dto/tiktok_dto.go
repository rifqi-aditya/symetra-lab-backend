package dto

import (
	"time"

	"symetra-lab-backend-v2/internal/domain/tiktok"
)

// TikTokShopResponse sengaja tidak memuat access_token / refresh_token / shop_cipher.
type TikTokShopResponse struct {
	ID                   uint64    `json:"id"`
	ShopID               string    `json:"shop_id"`
	ShopName             string    `json:"shop_name"`
	Region               string    `json:"region"`
	SellerType           string    `json:"seller_type"`
	IsTokenExpired       bool      `json:"is_token_expired"`
	AccessTokenExpiresAt time.Time `json:"access_token_expires_at"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

func ToTikTokShopResponse(s *tiktok.TikTokShop) TikTokShopResponse {
	return TikTokShopResponse{
		ID:                   s.ID(),
		ShopID:               s.ShopID(),
		ShopName:             s.ShopName(),
		Region:               s.Region(),
		SellerType:           s.SellerType(),
		IsTokenExpired:       s.IsTokenExpired(),
		AccessTokenExpiresAt: s.AccessTokenExpiresAt(),
		CreatedAt:            s.CreatedAt(),
		UpdatedAt:            s.UpdatedAt(),
	}
}
