package product

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"symetra-lab-backend-v2/internal/domain/product"
	"symetra-lab-backend-v2/internal/domain/shopconfig"
)

type stubProductRepo struct {
	product.Repository
	products []*product.Product
	soldMap  map[uuid.UUID]int
}

func (s *stubProductRepo) FindAll(ctx context.Context, userID uuid.UUID, filter product.Filter) ([]*product.Product, int64, error) {
	return s.products, int64(len(s.products)), nil
}

func (s *stubProductRepo) GetTotalSoldMap(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]int, error) {
	return s.soldMap, nil
}

type stubShopConfigRepo struct {
	shopconfig.Repository
	mp  *shopconfig.MarketplacePlatform
	err error
}

func (s *stubShopConfigRepo) GetActiveMarketplace(ctx context.Context, userID uuid.UUID, platformName string) (*shopconfig.MarketplacePlatform, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.mp, nil
}

func TestListProductsUseCase_DynamicShopeeFee(t *testing.T) {
	userID := uuid.New()
	parentID := uuid.New()
	sku := "TEST-01"
	p, err := product.NewProduct(parentID, "Standard", &sku, "PLA", 50, 2)
	if err != nil {
		t.Fatalf("failed to construct product: %v", err)
	}
	p.SetPricing(6000, 10000)

	shopeeMP := shopconfig.ReconstructMarketplacePlatform(
		uuid.New(),
		userID,
		"Shopee",
		6.5, // commission
		2.0, // promo
		6.0, // free shipping => total 14.5%
		1250,
		true,
		time.Now(),
	)

	pRepo := &stubProductRepo{
		products: []*product.Product{p},
		soldMap:  map[uuid.UUID]int{p.ID(): 3},
	}
	sRepo := &stubShopConfigRepo{mp: shopeeMP}

	uc := NewListProductsUseCase(pRepo, sRepo)
	out, err := uc.Execute(context.Background(), userID, product.Filter{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(out.Items))
	}

	// (10000 + 1250) / (1 - 0.145) = 11250 / 0.855 = 13157.89 -> ceil to 50 = 13200
	got := out.Items[0].CostBreakdown.ShopeeRecommendedPrice
	if got != 13200 {
		t.Errorf("expected dynamic ShopeeRecommendedPrice 13200, got %f", got)
	}
}

func TestListProductsUseCase_FallbackWhenShopConfigNilOrNotFound(t *testing.T) {
	userID := uuid.New()
	parentID := uuid.New()
	sku := "TEST-02"
	p, _ := product.NewProduct(parentID, "Standard", &sku, "PLA", 50, 2)
	p.SetPricing(6000, 10000)

	pRepo := &stubProductRepo{
		products: []*product.Product{p},
		soldMap:  map[uuid.UUID]int{},
	}

	t.Run("nil shopConfigRepo falls back to 14% + 1250", func(t *testing.T) {
		uc := NewListProductsUseCase(pRepo, nil)
		out, err := uc.Execute(context.Background(), userID, product.Filter{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// (10000 + 1250) / 0.86 = 13081.39 -> ceil to 50 = 13100
		if got := out.Items[0].CostBreakdown.ShopeeRecommendedPrice; got != 13100 {
			t.Errorf("expected fallback 13100, got %f", got)
		}
	})

	t.Run("GetActiveMarketplace error falls back cleanly", func(t *testing.T) {
		sRepo := &stubShopConfigRepo{err: errors.New("not found")}
		uc := NewListProductsUseCase(pRepo, sRepo)
		out, err := uc.Execute(context.Background(), userID, product.Filter{})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got := out.Items[0].CostBreakdown.ShopeeRecommendedPrice; got != 13100 {
			t.Errorf("expected fallback 13100, got %f", got)
		}
	})
}
