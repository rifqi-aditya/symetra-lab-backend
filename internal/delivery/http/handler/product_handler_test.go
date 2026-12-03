package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	appHttp "symetra-lab-backend-v2/internal/delivery/http"
	"symetra-lab-backend-v2/internal/delivery/http/dto"
	"symetra-lab-backend-v2/internal/delivery/http/handler"
	"symetra-lab-backend-v2/internal/domain/product"
	"symetra-lab-backend-v2/internal/domain/shopconfig"
	productUC "symetra-lab-backend-v2/internal/usecase/product"
)

type mockShopConfigRepository struct {
	shopconfig.Repository
	mp  *shopconfig.MarketplacePlatform
	err error
}

func (m *mockShopConfigRepository) GetByUserID(ctx context.Context, userID uuid.UUID) (*shopconfig.ShopConfig, error) {
	return nil, nil
}

func (m *mockShopConfigRepository) GetActiveMarketplace(ctx context.Context, userID uuid.UUID, platformName string) (*shopconfig.MarketplacePlatform, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.mp, nil
}

type mockProductRepository struct {
	parents         map[uuid.UUID]*product.ParentProduct
	variants        map[uuid.UUID]*product.Product
	orderedVariants map[uuid.UUID]bool
}

func newMockProductRepository() *mockProductRepository {
	return &mockProductRepository{
		parents:         make(map[uuid.UUID]*product.ParentProduct),
		variants:        make(map[uuid.UUID]*product.Product),
		orderedVariants: make(map[uuid.UUID]bool),
	}
}

func (m *mockProductRepository) FindAll(ctx context.Context, userID uuid.UUID, filter product.Filter) ([]*product.Product, int64, error) {
	var list []*product.Product
	for _, v := range m.variants {
		if v.UserID() == userID {
			list = append(list, v)
		}
	}
	return list, int64(len(list)), nil
}

func (m *mockProductRepository) FindByID(ctx context.Context, userID, id uuid.UUID) (*product.Product, error) {
	v, ok := m.variants[id]
	if !ok || (v.UserID() != uuid.Nil && v.UserID() != userID) {
		return nil, product.ErrNotFound
	}
	return v, nil
}

func (m *mockProductRepository) FindBySKU(ctx context.Context, userID uuid.UUID, sku string) (*product.Product, error) {
	for _, v := range m.variants {
		if v.SKU() != nil && *v.SKU() == sku {
			return v, nil
		}
	}
	return nil, product.ErrNotFound
}

func (m *mockProductRepository) Create(ctx context.Context, p *product.Product) error {
	m.variants[p.ID()] = p
	if parent, ok := m.parents[p.ParentID()]; ok {
		parent.SetVariants(append(parent.Variants(), p))
	}
	return nil
}

func (m *mockProductRepository) Update(ctx context.Context, p *product.Product) error {
	m.variants[p.ID()] = p
	return nil
}

func (m *mockProductRepository) Delete(ctx context.Context, userID, id uuid.UUID) error {
	if m.orderedVariants[id] {
		return product.ErrCannotDeleteOrderedProduct
	}
	delete(m.variants, id)
	return nil
}

func (m *mockProductRepository) GetTotalSoldMap(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]int, error) {
	return make(map[uuid.UUID]int), nil
}

func (m *mockProductRepository) GetSoldQtyByID(ctx context.Context, userID, productID uuid.UUID) (int, error) {
	if m.orderedVariants[productID] {
		return 5, nil
	}
	return 0, nil
}

func (m *mockProductRepository) FindAllWithoutSKU(ctx context.Context, userID uuid.UUID) ([]*product.Product, error) {
	return nil, nil
}

func (m *mockProductRepository) FindAllParents(ctx context.Context, userID uuid.UUID, filter product.Filter) ([]*product.ParentProduct, int64, error) {
	var list []*product.ParentProduct
	for _, p := range m.parents {
		if p.UserID() == userID {
			list = append(list, p)
		}
	}
	return list, int64(len(list)), nil
}

func (m *mockProductRepository) FindParentByID(ctx context.Context, userID, id uuid.UUID) (*product.ParentProduct, error) {
	p, ok := m.parents[id]
	if !ok || p.UserID() != userID {
		return nil, product.ErrNotFound
	}
	return p, nil
}

func (m *mockProductRepository) FindParentBySKU(ctx context.Context, userID uuid.UUID, parentSKU string) (*product.ParentProduct, error) {
	for _, p := range m.parents {
		if p.ParentSKU() == parentSKU && p.UserID() == userID {
			return p, nil
		}
	}
	return nil, product.ErrNotFound
}

func (m *mockProductRepository) CreateParent(ctx context.Context, pp *product.ParentProduct) error {
	m.parents[pp.ID()] = pp
	return nil
}

func (m *mockProductRepository) UpdateParent(ctx context.Context, pp *product.ParentProduct) error {
	m.parents[pp.ID()] = pp
	return nil
}

func (m *mockProductRepository) DeleteParent(ctx context.Context, userID, id uuid.UUID) error {
	delete(m.parents, id)
	return nil
}

func (m *mockProductRepository) FindVariantsByParentID(ctx context.Context, parentID uuid.UUID) ([]*product.Product, error) {
	var list []*product.Product
	for _, v := range m.variants {
		if v.ParentID() == parentID {
			list = append(list, v)
		}
	}
	return list, nil
}

func (m *mockProductRepository) FindParentSummaries(ctx context.Context, userID uuid.UUID) ([]*product.ParentProductSummary, error) {
	var list []*product.ParentProductSummary
	for _, p := range m.parents {
		if p.UserID() != userID {
			continue
		}
		var variants []*product.Product
		for _, v := range m.variants {
			if v.ParentID() == p.ID() {
				variants = append(variants, v)
			}
		}

		minPrice := 0.0
		maxPrice := 0.0
		totalSold := 0
		if len(variants) > 0 {
			minPrice = variants[0].BaseSellingPrice()
			maxPrice = variants[0].BaseSellingPrice()
			for _, v := range variants {
				if v.BaseSellingPrice() < minPrice {
					minPrice = v.BaseSellingPrice()
				}
				if v.BaseSellingPrice() > maxPrice {
					maxPrice = v.BaseSellingPrice()
				}
				if m.orderedVariants[v.ID()] {
					totalSold += 5
				}
			}
		}

		list = append(list, &product.ParentProductSummary{
			ID:           p.ID(),
			ParentSKU:    p.ParentSKU(),
			Name:         p.Name(),
			CategoryID:   p.CategoryID(),
			CategoryName: p.CategoryName(),
			ThumbnailURL: p.ThumbnailURL(),
			DesignLink:   p.DesignLink(),
			VariantCount: len(variants),
			MinPrice:     minPrice,
			MaxPrice:     maxPrice,
			TotalSold:    totalSold,
			CreatedAt:    p.CreatedAt(),
			UpdatedAt:    p.UpdatedAt(),
		})
	}
	return list, nil
}

func (m *mockProductRepository) FindParentDetailByID(ctx context.Context, id, userID uuid.UUID) (*product.ParentProduct, error) {
	p, ok := m.parents[id]
	if !ok || p.UserID() != userID {
		return nil, product.ErrNotFound
	}
	var childVariants []*product.Product
	for _, v := range m.variants {
		if v.ParentID() == p.ID() {
			childVariants = append(childVariants, v)
		}
	}
	p.SetVariants(childVariants)
	return p, nil
}

func (m *mockProductRepository) DeleteVariant(ctx context.Context, variantID, userID uuid.UUID) error {
	v, ok := m.variants[variantID]
	if !ok {
		return product.ErrNotFound
	}
	if v.UserID() != uuid.Nil && v.UserID() != userID {
		return product.ErrNotFound
	}
	if m.orderedVariants[variantID] {
		return product.ErrCannotDeleteOrderedProduct
	}
	delete(m.variants, variantID)
	return nil
}

func (m *mockProductRepository) GetParentTotalSold(ctx context.Context, parentID uuid.UUID) (int, error) {
	total := 0
	for _, v := range m.variants {
		if v.ParentID() == parentID {
			total += v.TimesOrdered()
		}
	}
	return total, nil
}

func TestParentProductAndVariants(t *testing.T) {
	repo := newMockProductRepository()
	userID := uuid.New()
	shopCfgRepo := &mockShopConfigRepository{
		mp: shopconfig.ReconstructMarketplacePlatform(
			uuid.New(),
			userID,
			"Shopee",
			6.5, // commission
			2.0, // promo
			4.0, // free shipping => total 12.5%
			1250,
			true,
			time.Now(),
		),
	}

	listUC := productUC.NewListProductsUseCase(repo, shopCfgRepo)
	getUC := productUC.NewGetProductUseCase(repo, shopCfgRepo, nil, nil, nil)
	createUC := productUC.NewCreateProductUseCase(repo, shopCfgRepo, nil, nil, nil, nil)
	updateUC := productUC.NewUpdateProductUseCase(repo, shopCfgRepo, nil, nil, nil, nil)
	deleteUC := productUC.NewDeleteProductUseCase(repo)
	autoGenUC := productUC.NewAutoGenerateSKUsUseCase(repo)

	h := handler.NewProductHandler(listUC, getUC, createUC, updateUC, deleteUC, autoGenUC, repo, shopCfgRepo)

	e := echo.New()
	routerCfg := appHttp.RouterConfig{
		ProductHandler: h,
	}
	appHttp.SetupRouter(e, routerCfg)

	// Seed Parent Product
	parent, err := product.NewParentProduct(userID, "Dragon Figurine", "PAR-DRG", nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("failed to create parent: %v", err)
	}
	_ = repo.CreateParent(context.Background(), parent)

	// Seed Variant 1 (Standard)
	sku1 := "DRG-STD"
	var1, _ := product.NewProduct(parent.ID(), "Standard", &sku1, "PLA", 50.0, 3.5)
	var1.SetParent(parent)
	var1.SetPricing(15000, 35000)
	_ = repo.Create(context.Background(), var1)

	// Seed Variant 2 (Large)
	sku2 := "DRG-LRG"
	var2, _ := product.NewProduct(parent.ID(), "Large", &sku2, "PLA", 120.0, 8.0)
	var2.SetParent(parent)
	var2.SetPricing(35000, 85000)
	_ = repo.Create(context.Background(), var2)

	// Mark var1 as ordered
	repo.orderedVariants[var1.ID()] = true

	t.Run("GET /api/v1/parent-products should return parent summaries with variant stats", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/parent-products", nil)
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d (body: %s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool                              `json:"success"`
			Data    []dto.ParentProductSummaryResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if len(resp.Data) != 1 {
			t.Fatalf("expected 1 parent product summary, got %d", len(resp.Data))
		}
		summary := resp.Data[0]
		if summary.Name != "Dragon Figurine" {
			t.Errorf("expected name 'Dragon Figurine', got '%s'", summary.Name)
		}
		if summary.VariantCount != 2 {
			t.Errorf("expected variant_count 2, got %d", summary.VariantCount)
		}
		if summary.MinPrice != 35000 {
			t.Errorf("expected min_price 35000, got %f", summary.MinPrice)
		}
		if summary.MaxPrice != 85000 {
			t.Errorf("expected max_price 85000, got %f", summary.MaxPrice)
		}
		// (35000 + 1250) / (1 - 0.125) = 41428.57 -> ceil to 50 = 41450
		if summary.MinShopeePrice != 41450 {
			t.Errorf("expected min_shopee_price 41450, got %f", summary.MinShopeePrice)
		}
		// (85000 + 1250) / (1 - 0.125) = 98571.42 -> ceil to 50 = 98600
		if summary.MaxShopeePrice != 98600 {
			t.Errorf("expected max_shopee_price 98600, got %f", summary.MaxShopeePrice)
		}
		if summary.TotalSold != 5 {
			t.Errorf("expected total_sold 5, got %d", summary.TotalSold)
		}
	})

	t.Run("GET /api/v1/parent-products/:id should return parent detail with child variants", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/v1/parent-products/%s", parent.ID()), nil)
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d (body: %s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool                             `json:"success"`
			Data    dto.ParentProductDetailResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if resp.Data.ID != parent.ID() {
			t.Errorf("expected parent ID %s, got %s", parent.ID(), resp.Data.ID)
		}
		if len(resp.Data.Variants) != 2 {
			t.Errorf("expected 2 variants, got %d", len(resp.Data.Variants))
		}
		for _, v := range resp.Data.Variants {
			switch v.BaseSellingPrice {
			case 35000:
				if v.CostBreakdown.ShopeeRecommendedPrice != 41450 {
					t.Errorf("expected variant ShopeeRecommendedPrice 41450, got %f", v.CostBreakdown.ShopeeRecommendedPrice)
				}
			case 85000:
				if v.CostBreakdown.ShopeeRecommendedPrice != 98600 {
					t.Errorf("expected variant ShopeeRecommendedPrice 98600, got %f", v.CostBreakdown.ShopeeRecommendedPrice)
				}
			}
		}
	})

	t.Run("GET /api/v1/products should return dynamic shopee_recommended_price", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/products", nil)
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d (body: %s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool                          `json:"success"`
			Data    []dto.ProductListItemResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}
		if len(resp.Data) != 2 {
			t.Fatalf("expected 2 products, got %d", len(resp.Data))
		}
		for _, item := range resp.Data {
			switch item.BaseSellingPrice {
			case 35000:
				if item.ShopeeRecommendedPrice != 41450 {
					t.Errorf("expected list item shopee_recommended_price 41450, got %f", item.ShopeeRecommendedPrice)
				}
			case 85000:
				if item.ShopeeRecommendedPrice != 98600 {
					t.Errorf("expected list item shopee_recommended_price 98600, got %f", item.ShopeeRecommendedPrice)
				}
			}
		}
	})

	t.Run("POST /api/v1/parent-products/:id/variants should validate required variant_name", func(t *testing.T) {
		payload := map[string]interface{}{
			"variant_name":             "",
			"default_weight_grams":    45.0,
			"default_print_time_hours": 2.5,
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/parent-products/%s/variants", parent.ID()), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for empty variant_name, got %d", rec.Code)
		}
	})

	var createdVariantID uuid.UUID
	t.Run("POST /api/v1/parent-products/:id/variants should successfully create a new variant", func(t *testing.T) {
		sku := "DRG-MINI"
		sellingPrice := 25000.0
		payload := dto.CreateVariantRequest{
			VariantName:           "Miniature",
			SKU:                   &sku,
			DefaultWeightGrams:    25.0,
			DefaultPrintTimeHours: 1.5,
			TargetMarginPercent:   35,
			BaseSellingPrice:      &sellingPrice,
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/v1/parent-products/%s/variants", parent.ID()), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected status 201, got %d (body: %s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool                `json:"success"`
			Data    dto.ProductResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if resp.Data.VariantName != "Miniature" {
			t.Errorf("expected variant_name 'Miniature', got '%s'", resp.Data.VariantName)
		}
		if resp.Data.BaseSellingPrice != 25000.0 {
			t.Errorf("expected base_selling_price 25000, got %f", resp.Data.BaseSellingPrice)
		}
		// (25000 + 1250) / (1 - 0.125) = 26250 / 0.875 = 30000
		if resp.Data.CostBreakdown.ShopeeRecommendedPrice != 30000.0 {
			t.Errorf("expected created variant shopee_recommended_price 30000, got %f", resp.Data.CostBreakdown.ShopeeRecommendedPrice)
		}
		createdVariantID = resp.Data.ID
	})

	t.Run("PUT /api/v1/products/variants/:variant_id should update variant specifications", func(t *testing.T) {
		updatedName := "Miniature V2"
		updatedWeight := 28.0
		updatedPrice := 40000.0
		payload := dto.UpdateVariantRequest{
			VariantName:        &updatedName,
			DefaultWeightGrams: &updatedWeight,
			BaseSellingPrice:   &updatedPrice,
		}
		body, _ := json.Marshal(payload)
		req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/products/variants/%s", createdVariantID), bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d (body: %s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool                `json:"success"`
			Data    dto.ProductResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		if resp.Data.VariantName != "Miniature V2" {
			t.Errorf("expected updated variant_name 'Miniature V2', got '%s'", resp.Data.VariantName)
		}
		if resp.Data.DefaultWeightGrams != 28.0 {
			t.Errorf("expected updated default_weight_grams 28.0, got %f", resp.Data.DefaultWeightGrams)
		}
		// (40000 + 1250) / (1 - 0.125) = 41250 / 0.875 = 47142.85 -> ceil to 50 = 47150
		if resp.Data.CostBreakdown.ShopeeRecommendedPrice != 47150.0 {
			t.Errorf("expected updated variant shopee_recommended_price 47150, got %f", resp.Data.CostBreakdown.ShopeeRecommendedPrice)
		}
	})

	t.Run("DELETE /api/v1/products/variants/:variant_id should prevent deleting variant with order history", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/products/variants/%s", var1.ID()), nil)
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for ordered variant deletion, got %d (body: %s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("DELETE /api/v1/products/variants/:variant_id should delete un-ordered variant", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/v1/products/variants/%s", createdVariantID), nil)
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d (body: %s)", rec.Code, rec.Body.String())
		}
	})
}

func TestCreateParentProduct(t *testing.T) {
	repo := newMockProductRepository()
	userID := uuid.New()

	listUC := productUC.NewListProductsUseCase(repo, nil)
	getUC := productUC.NewGetProductUseCase(repo, nil, nil, nil, nil)
	createUC := productUC.NewCreateProductUseCase(repo, nil, nil, nil, nil, nil)
	updateUC := productUC.NewUpdateProductUseCase(repo, nil, nil, nil, nil, nil)
	deleteUC := productUC.NewDeleteProductUseCase(repo)
	autoGenUC := productUC.NewAutoGenerateSKUsUseCase(repo)

	h := handler.NewProductHandler(listUC, getUC, createUC, updateUC, deleteUC, autoGenUC, repo, nil)

	e := echo.New()
	routerCfg := appHttp.RouterConfig{
		ProductHandler: h,
	}
	appHttp.SetupRouter(e, routerCfg)

	t.Run("POST /api/v1/parent-products should create master parent product with explicit SKU", func(t *testing.T) {
		catID := uuid.New()
		parentSKU := "PAR-DRAGON-01"
		desc := "A fearsome desk dragon"
		thumb := "https://example.com/thumb.jpg"
		link := "https://makerworld.com/models/123"

		payload := dto.CreateParentProductRequest{
			Name:         "Articulated Dragon",
			ParentSKU:    &parentSKU,
			CategoryID:   &catID,
			Description:  &desc,
			ThumbnailURL: &thumb,
			DesignLink:   &link,
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/parent-products", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected status 201, got %d (body: %s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool                   `json:"success"`
			Data    map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to parse json response: %v", err)
		}

		if resp.Data["name"] != "Articulated Dragon" {
			t.Errorf("expected name 'Articulated Dragon', got '%v'", resp.Data["name"])
		}
		if resp.Data["parent_sku"] != "PAR-DRAGON-01" {
			t.Errorf("expected parent_sku 'PAR-DRAGON-01', got '%v'", resp.Data["parent_sku"])
		}
		if resp.Data["id"] == nil || resp.Data["id"] == "" {
			t.Errorf("expected id in response data, got nil/empty")
		}
	})

	t.Run("POST /api/v1/parent-products should auto-generate parent_sku if omitted", func(t *testing.T) {
		payload := dto.CreateParentProductRequest{
			Name: "Auto SKU Product",
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/parent-products", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected status 201, got %d (body: %s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Success bool                   `json:"success"`
			Data    map[string]interface{} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to parse json response: %v", err)
		}

		sku, ok := resp.Data["parent_sku"].(string)
		if !ok || sku == "" {
			t.Fatalf("expected non-empty parent_sku, got %v", resp.Data["parent_sku"])
		}
	})

	t.Run("POST /api/v1/parent-products should return 400 when name is empty", func(t *testing.T) {
		payload := dto.CreateParentProductRequest{
			Name: "   ",
		}
		body, _ := json.Marshal(payload)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/parent-products", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected status 400 for empty name, got %d", rec.Code)
		}
	})
}

func TestParentProduct_ZeroVariants_ShopeePriceZero(t *testing.T) {
	repo := newMockProductRepository()
	userID := uuid.New()
	shopCfgRepo := &mockShopConfigRepository{
		mp: shopconfig.ReconstructMarketplacePlatform(
			uuid.New(), userID, "Shopee", 6.5, 2.0, 4.0, 1250, true, time.Now(),
		),
	}

	parent, _ := product.NewParentProduct(userID, "Empty Product", "PAR-EMPTY", nil, nil, nil, nil)
	_ = repo.CreateParent(context.Background(), parent)

	h := handler.NewProductHandler(
		productUC.NewListProductsUseCase(repo, shopCfgRepo),
		productUC.NewGetProductUseCase(repo, shopCfgRepo, nil, nil, nil),
		productUC.NewCreateProductUseCase(repo, shopCfgRepo, nil, nil, nil, nil),
		productUC.NewUpdateProductUseCase(repo, shopCfgRepo, nil, nil, nil, nil),
		productUC.NewDeleteProductUseCase(repo),
		productUC.NewAutoGenerateSKUsUseCase(repo),
		repo,
		shopCfgRepo,
	)

	e := echo.New()
	appHttp.SetupRouter(e, appHttp.RouterConfig{ProductHandler: h})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/parent-products", nil)
	req.Header.Set("X-User-ID", userID.String())
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}

	var resp struct {
		Success bool                               `json:"success"`
		Data    []dto.ParentProductSummaryResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}
	if len(resp.Data) != 1 {
		t.Fatalf("expected 1 summary, got %d", len(resp.Data))
	}
	if resp.Data[0].MinShopeePrice != 0 || resp.Data[0].MaxShopeePrice != 0 {
		t.Errorf("expected 0 shopee prices for parent with 0 variants, got min=%f max=%f",
			resp.Data[0].MinShopeePrice, resp.Data[0].MaxShopeePrice)
	}
}

