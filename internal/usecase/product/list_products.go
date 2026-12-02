package product

import (
	"context"
	"sort"
	"sync"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/internal/domain/costing"
	"symetra-lab-backend-v2/internal/domain/product"
	"symetra-lab-backend-v2/internal/domain/shopconfig"
)

type ProductItemOutput struct {
	Product       *product.Product
	TotalSold     int
	CostBreakdown costing.ProductCostBreakdown
}

type ListProductsOutput struct {
	Items      []ProductItemOutput
	TotalCount int64
}

type ListProductsUseCase struct {
	productRepo    product.Repository
	shopConfigRepo shopconfig.Repository
}

func NewListProductsUseCase(pRepo product.Repository, sConfigRepo shopconfig.Repository) *ListProductsUseCase {
	return &ListProductsUseCase{
		productRepo:    pRepo,
		shopConfigRepo: sConfigRepo,
	}
}

func (uc *ListProductsUseCase) Execute(ctx context.Context, userID uuid.UUID, filter product.Filter) (*ListProductsOutput, error) {
	var (
		products []*product.Product
		total    int64
		errProd  error
		soldMap  map[uuid.UUID]int
		mpInput  *costing.MarketplacePlatformInput
	)

	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		products, total, errProd = uc.productRepo.FindAll(ctx, userID, filter)
	}()

	go func() {
		defer wg.Done()
		var errSold error
		soldMap, errSold = uc.productRepo.GetTotalSoldMap(ctx, userID)
		if errSold != nil {
			soldMap = make(map[uuid.UUID]int)
		}
	}()

	go func() {
		defer wg.Done()
		if uc.shopConfigRepo == nil {
			return
		}
		if mp, err := uc.shopConfigRepo.GetActiveMarketplace(ctx, userID, "shopee"); err == nil && mp != nil {
			mpInput = &costing.MarketplacePlatformInput{
				CommissionPercent:   mp.CommissionPercent(),
				PromoFeePercent:     mp.PromoFeePercent(),
				FreeShippingPercent: mp.FreeShippingPercent(),
				OrderFeeIDR:         mp.OrderFeeIDR(),
				IsActive:            mp.IsActive(),
			}
		}
	}()

	wg.Wait()

	if errProd != nil {
		return nil, errProd
	}

	items := make([]ProductItemOutput, len(products))
	for i, p := range products {
		shopeeRecommended := costing.CalculateShopeePrice(p.BaseSellingPrice(), mpInput)
		cb := costing.ProductCostBreakdown{
			BaseHPP:                p.BaseHPP(),
			BaseSellingPrice:       p.BaseSellingPrice(),
			TargetMarginPercent:    p.TargetMarginPercent(),
			ShopeeRecommendedPrice: shopeeRecommended,
		}
		items[i] = ProductItemOutput{
			Product:       p,
			TotalSold:     soldMap[p.ID()],
			CostBreakdown: cb,
		}
	}

	// Sort: TotalSold DESC -> CreatedAt DESC (Best Sellers first)
	sort.Slice(items, func(i, j int) bool {
		if items[i].TotalSold != items[j].TotalSold {
			return items[i].TotalSold > items[j].TotalSold
		}
		return items[i].Product.CreatedAt().After(items[j].Product.CreatedAt())
	})

	return &ListProductsOutput{
		Items:      items,
		TotalCount: total,
	}, nil
}
