package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	appHttp "symetra-lab-backend-v2/internal/delivery/http"
	"symetra-lab-backend-v2/internal/delivery/http/dto"
	"symetra-lab-backend-v2/internal/delivery/http/handler"
	"symetra-lab-backend-v2/internal/domain/shopconfig"
	shopUC "symetra-lab-backend-v2/internal/usecase/shopconfig"
)

type inMemoryShopConfigRepo struct {
	shopconfig.Repository
	platforms []*shopconfig.MarketplacePlatform
}

func (r *inMemoryShopConfigRepo) CreateMarketplace(ctx context.Context, p *shopconfig.MarketplacePlatform) error {
	r.platforms = append(r.platforms, p)
	return nil
}

func (r *inMemoryShopConfigRepo) ListMarketplaces(ctx context.Context, userID uuid.UUID) ([]*shopconfig.MarketplacePlatform, error) {
	return r.platforms, nil
}

func TestShopConfigHandler_MarketplaceIsActiveDefaultAndActiveOnlyFilter(t *testing.T) {
	repo := &inMemoryShopConfigRepo{}
	userID := uuid.New()

	h := handler.NewShopConfigHandler(
		shopUC.NewGetShopConfigUseCase(repo),
		shopUC.NewUpdateShopConfigUseCase(repo),
		shopUC.NewListMarketplacesUseCase(repo),
		shopUC.NewCreateMarketplaceUseCase(repo),
		shopUC.NewUpdateMarketplaceUseCase(repo),
		shopUC.NewDeleteMarketplaceUseCase(repo),
	)

	e := echo.New()
	appHttp.SetupRouter(e, appHttp.RouterConfig{ShopConfigHandler: h})

	t.Run("POST /api/v1/config/marketplaces defaults is_active to true when omitted", func(t *testing.T) {
		body := []byte(`{"name":"Shopee","commission_percent":6.5,"promo_fee_percent":2.0,"free_shipping_percent":4.0,"order_fee_idr":1250}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/config/marketplaces", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d (%s)", rec.Code, rec.Body.String())
		}

		var resp struct {
			Data dto.MarketplacePlatformResponse `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to decode: %v", err)
		}
		if !resp.Data.IsActive {
			t.Errorf("expected is_active=true when omitted, got false")
		}
	})

	t.Run("POST /api/v1/config/marketplaces respects explicit is_active=false and GET active_only=true filters it out", func(t *testing.T) {
		body := []byte(`{"name":"Tokopedia","commission_percent":5.0,"promo_fee_percent":2.0,"free_shipping_percent":4.0,"order_fee_idr":1250,"is_active":false}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/config/marketplaces", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", userID.String())
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d", rec.Code)
		}

		var createResp struct {
			Data dto.MarketplacePlatformResponse `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &createResp)
		if createResp.Data.IsActive {
			t.Errorf("expected is_active=false when explicitly false, got true")
		}

		// GET ?active_only=true must return only Shopee (active), not Tokopedia (inactive)
		reqActive := httptest.NewRequest(http.MethodGet, "/api/v1/config/marketplaces?active_only=true", nil)
		reqActive.Header.Set("X-User-ID", userID.String())
		recActive := httptest.NewRecorder()
		e.ServeHTTP(recActive, reqActive)

		if recActive.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", recActive.Code)
		}
		var listResp struct {
			Data []dto.MarketplacePlatformResponse `json:"data"`
		}
		if err := json.Unmarshal(recActive.Body.Bytes(), &listResp); err != nil {
			t.Fatalf("failed to decode: %v", err)
		}
		if len(listResp.Data) != 1 || listResp.Data[0].Name != "Shopee" {
			t.Errorf("expected only active platform 'Shopee', got %+v", listResp.Data)
		}
	})
}
