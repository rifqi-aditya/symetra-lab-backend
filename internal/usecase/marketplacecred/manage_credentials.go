package marketplacecred

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/config"
	domainCred "symetra-lab-backend-v2/internal/domain/marketplacecred"
	pkgShopee "symetra-lab-backend-v2/pkg/shopee"
	pkgTikTok "symetra-lab-backend-v2/pkg/tiktok"
)

type UseCase struct {
	repo domainCred.Repository
	cfg  *config.Config
}

func NewUseCase(repo domainCred.Repository, cfg *config.Config) *UseCase {
	return &UseCase{
		repo: repo,
		cfg:  cfg,
	}
}

// ListCredentials mengembalikan semua kredensial yang tersimpan di DB
func (uc *UseCase) ListCredentials(ctx context.Context) ([]*domainCred.MarketplaceCredential, error) {
	return uc.repo.FindAll(ctx)
}

// SaveCredential menyimpan atau memperbarui kredensial untuk platform tertentu
func (uc *UseCase) SaveCredential(
	ctx context.Context,
	platformStr, partnerID, partnerKey, pushKey, redirectURL string,
	isProduction bool,
) (*domainCred.MarketplaceCredential, error) {
	platform := domainCred.Platform(strings.ToUpper(strings.TrimSpace(platformStr)))

	// Tangani kasus KEEP_EXISTING jika kredensial sudah ada sebelumnya
	existing, _ := uc.repo.FindByPlatform(ctx, platform)
	if existing != nil {
		if partnerKey == "KEEP_EXISTING" || partnerKey == "" {
			partnerKey = existing.PartnerKey()
		}
		if pushKey == "KEEP_EXISTING" {
			pushKey = existing.PushKey()
		}
	} else {
		if partnerKey == "KEEP_EXISTING" || partnerKey == "" {
			if uc.cfg != nil && uc.cfg.ShopeePartnerKey != "" {
				partnerKey = uc.cfg.ShopeePartnerKey
			}
		}
		if pushKey == "KEEP_EXISTING" || pushKey == "" {
			if uc.cfg != nil && uc.cfg.ShopeePushPartnerKey != "" {
				pushKey = uc.cfg.ShopeePushPartnerKey
			}
		}
	}

	cred, err := domainCred.NewMarketplaceCredential(platform, partnerID, partnerKey, redirectURL, isProduction)
	if err != nil {
		return nil, err
	}
	cred.SetPushKey(pushKey)

	if err := uc.repo.Save(ctx, cred); err != nil {
		return nil, err
	}

	return uc.repo.FindByPlatform(ctx, platform)
}

// DeleteCredential menghapus kredensial berdasarkan ID
func (uc *UseCase) DeleteCredential(ctx context.Context, id uuid.UUID) error {
	return uc.repo.Delete(ctx, id)
}

// GetShopeeClient membuat atau mengembalikan instance Shopee Client yang dikonfigurasi secara dinamis
// Prioritas:
// 1. Data kredensial aktif dari Database (`marketplace_credentials`)
// 2. Fallback kredensial dari `.env` (`config.Config`)
func (uc *UseCase) GetShopeeClient(ctx context.Context) (*pkgShopee.Client, error) {
	cred, err := uc.repo.FindByPlatform(ctx, domainCred.PlatformShopee)
	if err == nil && cred != nil && cred.PartnerID() != "" && cred.PartnerKey() != "" {
		partnerIDInt, parseErr := strconv.ParseInt(cred.PartnerID(), 10, 64)
		if parseErr == nil && partnerIDInt > 0 {
			redirectURL := cred.RedirectURL()
			isProd := cred.IsProduction()
			if uc.cfg != nil && (strings.EqualFold(uc.cfg.AppEnv, "production") || strings.EqualFold(uc.cfg.AppEnv, "prod")) {
				isProd = true
			}

			if redirectURL == "" || (isProd && strings.Contains(redirectURL, "localhost")) {
				if uc.cfg != nil && uc.cfg.ShopeeRedirectURL != "" && (!isProd || !strings.Contains(uc.cfg.ShopeeRedirectURL, "localhost")) {
					redirectURL = uc.cfg.ShopeeRedirectURL
				} else if isProd {
					redirectURL = "https://symetra-lab-backend.vercel.app/api/v1/shopee/callback"
				} else {
					redirectURL = "http://localhost:8080/api/v1/shopee/callback"
				}
			}

			return pkgShopee.NewClient(
				partnerIDInt,
				cred.PartnerKey(),
				isProd,
				redirectURL,
			), nil
		}
	}

	// Fallback to config if DB is unconfigured
	if uc.cfg != nil && uc.cfg.ShopeePartnerID > 0 && uc.cfg.ShopeePartnerKey != "" {
		return pkgShopee.NewClient(
			uc.cfg.ShopeePartnerID,
			uc.cfg.ShopeePartnerKey,
			uc.cfg.ShopeeIsProduction,
			uc.cfg.ShopeeRedirectURL,
		), nil
	}

	return nil, errors.New("kredensial Shopee Partner belum dikonfigurasi di database. Silakan isi melalui tombol Kredensial API di halaman Marketplace")
}

// GetTikTokClient membuat client TikTok Shop (Tokopedia). Prioritas:
// 1. Kredensial aktif di DB (platform TIKTOK, lalu TOKOPEDIA); partner_id = app_key, partner_key = app_secret
// 2. Fallback env: TIKTOK_APP_KEY, TIKTOK_APP_SECRET, TIKTOK_REDIRECT_URL
func (uc *UseCase) GetTikTokClient(ctx context.Context) (*pkgTikTok.Client, error) {
	for _, p := range []domainCred.Platform{domainCred.PlatformTikTok, domainCred.PlatformTokopedia} {
		cred, err := uc.repo.FindByPlatform(ctx, p)
		if err == nil && cred != nil && cred.PartnerID() != "" && cred.PartnerKey() != "" {
			return pkgTikTok.NewClient(cred.PartnerID(), cred.PartnerKey(), cred.RedirectURL()), nil
		}
	}

	if uc.cfg != nil && uc.cfg.TikTokAppKey != "" && uc.cfg.TikTokAppSecret != "" {
		return pkgTikTok.NewClient(uc.cfg.TikTokAppKey, uc.cfg.TikTokAppSecret, uc.cfg.TikTokRedirectURL), nil
	}

	return nil, errors.New("kredensial TikTok Shop (app key/secret) belum dikonfigurasi")
}

// TikTokWebhookCredential menampung pasangan AppKey & AppSecret untuk verifikasi HMAC webhook.
type TikTokWebhookCredential struct {
	AppKey    string
	AppSecret string
}

// GetTikTokWebhookCredentials mengumpulkan seluruh pasangan kandidat (AppKey, AppSecret)
// dari DB (TIKTOK / TOKOPEDIA) dan ENV agar verifikasi signature webhook selalu tahan rotasi kredensial.
func (uc *UseCase) GetTikTokWebhookCredentials(ctx context.Context) []TikTokWebhookCredential {
	var list []TikTokWebhookCredential
	seen := make(map[string]bool)
	add := func(k, s string) {
		if k == "" || s == "" {
			return
		}
		key := k + "|" + s
		if !seen[key] {
			seen[key] = true
			list = append(list, TikTokWebhookCredential{AppKey: k, AppSecret: s})
		}
	}

	for _, p := range []domainCred.Platform{domainCred.PlatformTikTok, domainCred.PlatformTokopedia} {
		cred, err := uc.repo.FindByPlatform(ctx, p)
		if err == nil && cred != nil {
			if cred.PushKey() != "" {
				add(cred.PartnerID(), cred.PushKey())
			}
			add(cred.PartnerID(), cred.PartnerKey())
		}
	}
	if uc.cfg != nil {
		add(uc.cfg.TikTokAppKey, uc.cfg.TikTokAppSecret)
	}
	return list
}

// GetShopeePushKey mengembalikan PushKey aktif (atau fallback ke PartnerKey) dari database
func (uc *UseCase) GetShopeePushKey(ctx context.Context) string {
	cred, err := uc.repo.FindByPlatform(ctx, domainCred.PlatformShopee)
	if err == nil && cred != nil {
		if cred.PushKey() != "" {
			return cred.PushKey()
		}
		if cred.PartnerKey() != "" {
			return cred.PartnerKey()
		}
	}
	return ""
}

// GetShopeePartnerKey mengembalikan PartnerKey aktif dari database
func (uc *UseCase) GetShopeePartnerKey(ctx context.Context) string {
	cred, err := uc.repo.FindByPlatform(ctx, domainCred.PlatformShopee)
	if err == nil && cred != nil && cred.PartnerKey() != "" {
		return cred.PartnerKey()
	}
	return ""
}

