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

// SyncOrders mengambil pesanan Tokopedia/TikTok Shop dalam N hari terakhir (default 30 hari)
// beserta rincian Finance API v202501 dan menyimpannya ke tabel orders terpadu + buku besar 8 pos kas.
func (uc *TikTokUseCases) SyncOrders(ctx context.Context, shopID string, days int) (int, error) {
	return uc.SyncOrdersWithSKUMap(ctx, shopID, days, nil)
}

// SyncOrdersWithSKUMap sama dengan SyncOrders, dengan dukungan fallback pemetaan product_id -> sku
// untuk pesanan historis yang belum memiliki seller_sku.
func (uc *TikTokUseCases) SyncOrdersWithSKUMap(ctx context.Context, shopID string, days int, productSKUMap map[string]string) (int, error) {
	if days <= 0 || days > 365 {
		days = 30
	}

	shop, err := uc.GetValidShop(ctx, shopID)
	if err != nil {
		return 0, err
	}
	client, err := uc.getClient(ctx)
	if err != nil {
		return 0, err
	}

	now := time.Now()
	from := now.AddDate(0, 0, -days)

	rawOrders, err := client.SearchOrders(shop.AccessToken(), shop.ShopCipher(), from, now)
	if err != nil {
		return 0, err
	}

	// Ambil seluruh estimasi transaksi belum settled (Finance API v202507) sekaligus dalam 1-2 call
	unsettledMap, _ := client.GetUnsettledTransactions(shop.AccessToken(), shop.ShopCipher())

	synced := 0
	for _, ro := range rawOrders {
		mapped := mapRawTikTokOrder(shop.ShopID(), ro, productSKUMap)

		// Tarik rincian settlement final (v202501) atau fallback ke estimasi unsettled (v202507) untuk order aktif
		if ro.Status != "CANCELLED" && ro.Status != "UNPAID" {
			var st *pkgTikTok.OrderSettlement
			var stErr error
			for attempt := 0; attempt < 3; attempt++ {
				if attempt > 0 {
					time.Sleep(time.Duration(attempt*400) * time.Millisecond)
				} else {
					time.Sleep(150 * time.Millisecond)
				}
				st, stErr = client.GetOrderSettlement(shop.AccessToken(), shop.ShopCipher(), ro.ID)
				if stErr == nil {
					break
				}
			}
			if (stErr != nil || st == nil || !st.IsSettled) && unsettledMap != nil {
				if est, ok := unsettledMap[ro.ID]; ok {
					st = est
					stErr = nil
				}
			}
			if stErr == nil && st != nil {
				mapped.HasSettlement = true
				mapped.IsSettled = st.IsSettled
				if st.RevenueAmount > 0 {
					mapped.GrossAmount = st.RevenueAmount
				}
				mapped.ChannelFee = st.TotalChannelFee
				mapped.CommissionFee = st.CommissionFee
				mapped.ServiceFee = st.ServiceFee
				mapped.ShippingServiceFee = st.ShippingServiceFee
				mapped.OrderProcessingFee = st.OrderProcessingFee
				mapped.TransactionFee = st.TransactionFee
				mapped.TaxAmount = st.TaxAmount
				if st.SellerDiscount > 0 {
					mapped.SellerDiscount = st.SellerDiscount
				}
				mapped.EscrowAmount = st.SettlementAmount
			}
		}

		if err := uc.repo.SaveOrder(ctx, mapped); err != nil {
			return synced, err
		}
		synced++
	}

	if synced > 0 {
		_ = uc.repo.SyncCashLedger(ctx)
	}
	return synced, nil
}

func mapRawTikTokOrder(shopID string, ro pkgTikTok.Order, productSKUMap map[string]string) *tiktok.TikTokOrder {
	createAt := time.Now()
	if ro.CreateTime > 0 {
		createAt = time.Unix(ro.CreateTime, 0)
	}
	updateAt := createAt
	if ro.UpdateTime > 0 {
		updateAt = time.Unix(ro.UpdateTime, 0)
	}
	var paidAt *time.Time
	if ro.PaidTime > 0 {
		t := time.Unix(ro.PaidTime, 0)
		paidAt = &t
	}
	var shipBy *time.Time
	if ro.RTSSLATime > 0 {
		t := time.Unix(ro.RTSSLATime, 0)
		shipBy = &t
	}

	customerName := "Tokopedia Buyer"
	if ro.RecipientAddress != nil && ro.RecipientAddress.Name != "" {
		customerName = ro.RecipientAddress.Name
	}

	// Agregasi line_items TikTok yang berulang untuk SKU yang sama menjadi quantity > 1.
	itemIndex := make(map[string]int)
	items := make([]tiktok.TikTokOrderItem, 0, len(ro.LineItems))
	for _, li := range ro.LineItems {
		sku := li.SellerSKU
		if sku == "" && productSKUMap != nil {
			if fallbackSKU, ok := productSKUMap[li.ProductID]; ok {
				sku = fallbackSKU
			}
		}
		key := li.ProductID + "|" + li.SkuID + "|" + sku
		price := pkgTikTok.ParseAmount(li.SalePrice)
		if price <= 0 {
			price = pkgTikTok.ParseAmount(li.OriginalPrice)
		}
		if idx, ok := itemIndex[key]; ok {
			items[idx].Quantity++
			continue
		}
		name := li.ProductName
		if li.SkuName != "" && li.SkuName != "Default" {
			name = name + " (" + li.SkuName + ")"
		}
		itemIndex[key] = len(items)
		items = append(items, tiktok.TikTokOrderItem{
			ProductID:   li.ProductID,
			SkuID:       li.SkuID,
			ProductName: name,
			SKU:         sku,
			Quantity:    1,
			UnitPrice:   price,
		})
	}

	gross := pkgTikTok.ParseAmount(ro.Payment.SubTotal)
	if gross <= 0 {
		gross = pkgTikTok.ParseAmount(ro.Payment.OriginalTotalProductPrice)
	}
	if gross <= 0 {
		gross = pkgTikTok.ParseAmount(ro.Payment.TotalAmount)
	}

	return &tiktok.TikTokOrder{
		OrderID:         ro.ID,
		ShopID:          shopID,
		RawStatus:       ro.Status,
		BuyerUserID:     ro.UserID,
		CustomerName:    customerName,
		BuyerMessage:    ro.BuyerMessage,
		CancelReason:    ro.CancelReason,
		ShippingCarrier: ro.ShippingProvider,
		TrackingNumber:  ro.TrackingNumber,
		GrossAmount:     gross,
		SellerDiscount:  pkgTikTok.ParseAmount(ro.Payment.SellerDiscount),
		CreateTime:      createAt,
		UpdateTime:      updateAt,
		PaidAt:          paidAt,
		ShipByDateTime:  shipBy,
		Items:           items,
	}
}
