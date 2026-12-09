package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"symetra-lab-backend-v2/internal/domain/finance"
	"symetra-lab-backend-v2/internal/domain/order"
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

// SaveOrder menyimpan/memperbarui pesanan Tokopedia ke tabel terpadu orders,
// order_marketplace_details, order_items, dan order_allocations (8 pos kas).
func (r *TikTokRepository) SaveOrder(ctx context.Context, o *tiktok.TikTokOrder) error {
	costingCache := loadCostingContextCache(r.db)

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existingOrder shopeeUnifiedOrderGORM
		_ = tx.Where("order_number = ?", o.OrderID).First(&existingOrder).Error

		orderID := existingOrder.ID
		if orderID == uuid.Nil {
			orderID = uuid.New()
		}

		userID := existingOrder.UserID
		if userID == uuid.Nil {
			var firstUser struct{ ID uuid.UUID }
			if err := tx.Raw("SELECT id FROM auth.users ORDER BY created_at ASC LIMIT 1").Scan(&firstUser).Error; err == nil && firstUser.ID != uuid.Nil {
				userID = firstUser.ID
			}
		}

		normalizedStatus := order.NormalizeMarketplaceStatus(order.ChannelTokopedia, o.RawStatus)
		isCancelled := normalizedStatus == "CANCELLED"

		// Proteksi data settlement lama: jika order sudah pernah PAID di DB tetapi
		// panggilan Finance API sementara gagal (HasSettlement == false), pertahankan data PAID-nya.
		preserveExistingPaid := !isCancelled && !o.HasSettlement && existingOrder.ID != uuid.Nil && existingOrder.PaymentStatus == "PAID" && existingOrder.NetAmount > 0

		paymentStatus := "UNPAID"
		if isCancelled {
			paymentStatus = "CANCELLED"
		} else if o.IsSettled && o.EscrowAmount > 0 {
			// Sama persis dengan aturan Shopee: hanya status PAID jika dana benar-benar cair (SETTLED).
			paymentStatus = "PAID"
		} else if preserveExistingPaid {
			paymentStatus = "PAID"
		}

		var totFil, totComp, totPack, totElec, totMaint, totDep, itemsTotal float64
		var itemsToInsert []shopeeUnifiedItemGORM

		for _, it := range o.Items {
			var existingItem shopeeUnifiedItemGORM
			existingQ := tx.Where("order_id = ?", orderID)
			if it.ProductID != "" {
				existingQ = existingQ.Where("channel_item_id = ?", it.ProductID)
				if it.SkuID != "" {
					existingQ = existingQ.Where("channel_model_id = ?", it.SkuID)
				}
			} else if it.SKU != "" {
				existingQ = existingQ.Where("sku = ?", it.SKU)
			}
			_ = existingQ.First(&existingItem).Error

			itemID := existingItem.ID
			if itemID == uuid.Nil {
				itemID = uuid.New()
			}

			var productID *uuid.UUID
			matchedSKU := strings.TrimSpace(it.SKU)
			mappingStatus := "UNMAPPED"
			prodTitle := it.ProductName
			var filCost, compCost, packCost, elecCost, maintCost, depCost, baseHPP, itemWeight, itemPrintTime float64

			// 1. Matching utama: cocokkan seller_sku ke products.sku
			var matchedProd *productGORM
			if matchedSKU != "" {
				var p productGORM
				if err := tx.Preload("Parent").Preload("Components").Preload("PackagingItems").
					Where("LOWER(TRIM(sku)) = LOWER(?)", matchedSKU).
					First(&p).Error; err == nil {
					matchedProd = &p
				}
			}

			// 2. Fallback: jika sebelumnya sudah terhubung pada item ini
			if matchedProd == nil && existingItem.ProductID != nil {
				var p productGORM
				if err := tx.Preload("Parent").Preload("Components").Preload("PackagingItems").
					Where("id = ?", *existingItem.ProductID).
					First(&p).Error; err == nil {
					matchedProd = &p
				}
			}

			if matchedProd != nil {
				pID := matchedProd.ID
				productID = &pID
				mappingStatus = "MATCHED"
				if matchedProd.SKU != nil && *matchedProd.SKU != "" {
					matchedSKU = *matchedProd.SKU
				}
				if matchedProd.Parent != nil && matchedProd.Parent.Name != "" {
					if matchedProd.VariantName != "" && matchedProd.VariantName != "Standard" {
						prodTitle = matchedProd.Parent.Name + " (" + matchedProd.VariantName + ")"
					} else {
						prodTitle = matchedProd.Parent.Name
					}
				}
				filCost, _, compCost, packCost, elecCost, maintCost, depCost, baseHPP, _ =
					computeItemCostsFromProductWithCache(tx, matchedProd, it.Quantity, it.UnitPrice, costingCache)
				itemWeight = matchedProd.DefaultWeightGrams * float64(it.Quantity)
				itemPrintTime = matchedProd.DefaultPrintTimeHours * float64(it.Quantity)
			}

			qty := it.Quantity
			if qty <= 0 {
				qty = 1
			}
			totFil += filCost * float64(qty)
			totComp += compCost * float64(qty)
			totPack += packCost * float64(qty)
			totElec += elecCost * float64(qty)
			totMaint += maintCost * float64(qty)
			totDep += depCost * float64(qty)
			itemsTotal += it.UnitPrice * float64(qty)

			itemsToInsert = append(itemsToInsert, shopeeUnifiedItemGORM{
				ID:               itemID,
				OrderID:          orderID,
				ChannelItemID:    it.ProductID,
				ChannelModelID:   it.SkuID,
				ProductName:      prodTitle,
				SKU:              matchedSKU,
				MappingStatus:    mappingStatus,
				Quantity:         qty,
				SellingPrice:     it.UnitPrice,
				HPP:              baseHPP,
				FilamentCost:     filCost,
				ComponentCost:    compCost,
				PackagingCost:    packCost,
				EnergyCost:       elecCost,
				MaintenanceCost:  maintCost,
				DepreciationCost: depCost,
				ProductID:        productID,
				WeightGrams:      itemWeight,
				PrintTimeHours:   itemPrintTime,
				CreatedAt:        o.CreateTime,
				UpdatedAt:        o.UpdateTime,
			})
		}

		grossAmount := o.GrossAmount
		if grossAmount <= 0 {
			grossAmount = itemsTotal
		}

		channelFee := 0.0
		netAmount := grossAmount - o.SellerDiscount
		if o.HasSettlement {
			channelFee = o.ChannelFee
			netAmount = o.EscrowAmount
		} else if preserveExistingPaid {
			grossAmount = existingOrder.GrossAmount
			channelFee = existingOrder.ChannelFee
			netAmount = existingOrder.NetAmount
		}

		var alloc finance.FundAllocationResult
		if isCancelled {
			grossAmount = 0
			channelFee = 0
			netAmount = 0
		} else {
			alloc = finance.AllocateOrderFunds(finance.FundAllocationInput{
				GrossAmount:           grossAmount,
				ChannelFee:            channelFee,
				SellerVoucherDiscount: o.SellerDiscount,
				NetAmount:             netAmount,
				FilamentCost:          totFil,
				ComponentCost:         totComp,
				PackagingCost:         totPack,
				ElectricityCost:       totElec,
				MaintenanceCost:       totMaint,
				DepreciationCost:      totDep,
			})
		}

		paidAt := o.PaidAt
		if paidAt == nil && existingOrder.PaidAt != nil {
			paidAt = existingOrder.PaidAt
		}

		orderRecord := shopeeUnifiedOrderGORM{
			ID:            orderID,
			UserID:        userID,
			OrderNumber:   o.OrderID,
			CustomerName:  o.CustomerName,
			Status:        normalizedStatus,
			Channel:       order.ChannelTokopedia,
			PaymentStatus: paymentStatus,
			GrossAmount:   grossAmount,
			ChannelFee:    channelFee,
			NetAmount:     alloc.NetAmount,
			COGSAmount:    alloc.COGSAmount,
			NetProfit:     alloc.NetProfit,
			PaidAt:        paidAt,
			CreatedAt:     o.CreateTime,
			UpdatedAt:     o.UpdateTime,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"customer_name", "status", "payment_status", "gross_amount", "channel_fee",
				"net_amount", "cogs_amount", "net_profit", "paid_at", "updated_at",
			}),
		}).Create(&orderRecord).Error; err != nil {
			return err
		}

		finStatus := "PENDING"
		if isCancelled {
			finStatus = "CANCELLED"
		} else if o.IsSettled || preserveExistingPaid {
			finStatus = "RELEASED"
		}

		var cancelReasonPtr *string
		if o.CancelReason != "" {
			cr := o.CancelReason
			cancelReasonPtr = &cr
		}

		mDetails := shopeeOrderMarketplaceGORM{
			OrderID:                  orderID,
			ShopID:                   o.ShopID,
			OrderSN:                  o.OrderID,
			BuyerUserID:              o.BuyerUserID,
			BuyerUsername:            o.CustomerName,
			MessageToSeller:          o.BuyerMessage,
			ShippingCarrier:          o.ShippingCarrier,
			TrackingNumber:           o.TrackingNumber,
			ShipByDateTime:           o.ShipByDateTime,
			CommissionFee:            o.CommissionFee,
			ServiceFee:               o.ServiceFee,
			ShippingServiceFee:       o.ShippingServiceFee,
			SellerTransactionFee:     o.TransactionFee,
			SellerOrderProcessingFee: o.OrderProcessingFee,
			TaxAmount:                o.TaxAmount,
			SellerVoucherDiscount:    o.SellerDiscount,
			EscrowAmount:             alloc.NetAmount,
			FinancialStatus:          finStatus,
			BuyerCancelReason:        cancelReasonPtr,
			CreatedAt:                o.CreateTime,
			UpdatedAt:                o.UpdateTime,
		}
		detailUpdateCols := []string{
			"shipping_carrier", "tracking_number", "ship_by_date_time",
			"commission_fee", "service_fee", "shipping_service_fee",
			"seller_transaction_fee", "seller_order_processing_fee", "tax_amount",
			"seller_voucher_discount", "escrow_amount", "financial_status",
			"buyer_cancel_reason", "updated_at",
		}
		if preserveExistingPaid {
			detailUpdateCols = []string{
				"shipping_carrier", "tracking_number", "ship_by_date_time",
				"buyer_cancel_reason", "updated_at",
			}
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "order_id"}},
			DoUpdates: clause.AssignmentColumns(detailUpdateCols),
		}).Create(&mDetails).Error; err != nil {
			return err
		}

		for _, itemG := range itemsToInsert {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"product_id", "sku", "mapping_status", "quantity", "selling_price",
					"hpp", "filament_cost", "component_cost", "packaging_cost",
					"energy_cost", "maintenance_cost", "depreciation_cost", "updated_at",
				}),
			}).Create(&itemG).Error; err != nil {
				return err
			}
		}

		allocMap := map[string]float64{
			"FILAMENT":     alloc.FundFilament,
			"EMERGENCY":    alloc.FundEmergency,
			"COMPONENT":    alloc.FundComponent,
			"PACKAGING":    alloc.FundPackaging,
			"ELECTRICITY":  alloc.FundElectricity,
			"MAINTENANCE":  alloc.FundMaintenance,
			"DEPRECIATION": alloc.FundDepreciation,
			"NET_PROFIT":   alloc.FundNetProfit,
		}
		return upsertOrderAllocations(tx, orderID, o.CreateTime, allocMap)
	})
}

func (r *TikTokRepository) FindUnsettledOrderNumbers(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var orderNumbers []string
	err := r.db.WithContext(ctx).
		Table("orders").
		Where("channel = ? AND payment_status != 'PAID' AND status != 'CANCELLED'", marketplacePlatformTokopedia).
		Order("created_at DESC").
		Limit(limit).
		Pluck("order_number", &orderNumbers).Error
	if err != nil {
		return nil, err
	}
	return orderNumbers, nil
}

func (r *TikTokRepository) SyncCashLedger(ctx context.Context) error {
	return SyncCashAccountLedger(ctx, r.db)
}
