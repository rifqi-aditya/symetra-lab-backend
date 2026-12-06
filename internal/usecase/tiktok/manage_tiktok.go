package tiktok

import (
	"context"
	"errors"
	"time"

	"symetra-lab-backend-v2/internal/domain/tiktok"
	credUC "symetra-lab-backend-v2/internal/usecase/marketplacecred"
	pkgTikTok "symetra-lab-backend-v2/pkg/tiktok"
)

type TikTokUseCases struct {
	repo   tiktok.Repository
	credUC *credUC.UseCase
}

func NewTikTokUseCases(repo tiktok.Repository, c *credUC.UseCase) *TikTokUseCases {
	return &TikTokUseCases{repo: repo, credUC: c}
}

func (uc *TikTokUseCases) getClient(ctx context.Context) (*pkgTikTok.Client, error) {
	if uc.credUC != nil {
		if cl, err := uc.credUC.GetTikTokClient(ctx); err == nil && cl.Configured() {
			return cl, nil
		}
	}
	return nil, tiktok.ErrAppNotConfig
}

// HandleCallback menukar auth_code dengan token, mengambil daftar toko (shop_cipher),
// lalu menyimpan setiap toko. Satu otorisasi bisa mencakup lebih dari satu toko.
func (uc *TikTokUseCases) HandleCallback(ctx context.Context, authCode string) ([]*tiktok.TikTokShop, error) {
	if authCode == "" {
		return nil, tiktok.ErrInvalidCallback
	}
	client, err := uc.getClient(ctx)
	if err != nil {
		return nil, err
	}

	token, err := client.GetAccessToken(authCode)
	if err != nil {
		return nil, err
	}

	shops, err := client.GetAuthorizedShops(token.AccessToken)
	if err != nil {
		return nil, err
	}
	if len(shops) == 0 {
		return nil, tiktok.ErrNoAuthorizedShop
	}

	now := time.Now()
	saved := make([]*tiktok.TikTokShop, 0, len(shops))
	for _, s := range shops {
		name := s.Name
		if name == "" {
			name = token.SellerName
		}
		region := s.Region
		if region == "" {
			region = token.SellerBaseRegion
		}
		shop := tiktok.ReconstructShop(
			0, s.ID, s.Cipher, name, region, s.SellerType, token.OpenID,
			token.AccessToken, token.RefreshToken,
			token.AccessExpiresAt(), token.RefreshExpiresAt(), now, now,
		)
		if err := uc.repo.SaveShop(ctx, shop); err != nil {
			return nil, err
		}
		stored, err := uc.repo.FindShop(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		saved = append(saved, stored)
	}
	return saved, nil
}

func (uc *TikTokUseCases) ListShops(ctx context.Context) ([]*tiktok.TikTokShop, error) {
	return uc.repo.FindAllShops(ctx)
}

// RefreshToken memperbarui token. Semua toko milik seller yang sama (open_id) berbagi token,
// jadi semuanya ikut diperbarui.
func (uc *TikTokUseCases) RefreshToken(ctx context.Context, shopID string) (*tiktok.TikTokShop, error) {
	shop, err := uc.repo.FindShop(ctx, shopID)
	if err != nil {
		return nil, err
	}
	client, err := uc.getClient(ctx)
	if err != nil {
		return nil, err
	}

	token, err := client.RefreshAccessToken(shop.RefreshToken())
	if err != nil {
		return nil, err
	}

	all, err := uc.repo.FindAllShops(ctx)
	if err != nil {
		return nil, err
	}
	for _, s := range all {
		if s.ShopID() != shop.ShopID() && (s.OpenID() == "" || s.OpenID() != shop.OpenID()) {
			continue
		}
		s.UpdateTokens(token.AccessToken, token.RefreshToken, token.AccessExpiresAt(), token.RefreshExpiresAt())
		if err := uc.repo.SaveShop(ctx, s); err != nil {
			return nil, err
		}
		if s.ShopID() == shop.ShopID() {
			shop = s
		}
	}
	return shop, nil
}

// GetValidShop mengembalikan toko dengan access token yang masih berlaku (auto-refresh).
func (uc *TikTokUseCases) GetValidShop(ctx context.Context, shopID string) (*tiktok.TikTokShop, error) {
	var shop *tiktok.TikTokShop
	var err error
	if shopID != "" {
		shop, err = uc.repo.FindShop(ctx, shopID)
		if errors.Is(err, tiktok.ErrShopNotFound) {
			shop, err = uc.repo.FindDefaultShop(ctx)
		}
	} else {
		shop, err = uc.repo.FindDefaultShop(ctx)
	}
	if err != nil {
		return nil, err
	}
	if shop.IsTokenExpired() {
		return uc.RefreshToken(ctx, shop.ShopID())
	}
	return shop, nil
}
