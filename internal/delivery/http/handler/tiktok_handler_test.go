package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"symetra-lab-backend-v2/config"
	pkgTikTok "symetra-lab-backend-v2/pkg/tiktok"
)

func TestTikTokHandler_HandlePushWebhook_SecurityAndHandshake(t *testing.T) {
	e := echo.New()
	cfg := &config.Config{
		TikTokAppKey:    "test_app_key",
		TikTokAppSecret: "test_app_secret",
		CronSecret:      "cron_secret_123",
	}
	h := NewTikTokHandler(cfg, nil, nil)

	t.Run("GET healthcheck returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tokopedia/webhook", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if err := h.HandlePushWebhook(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("POST empty body handshake returns 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tokopedia/webhook", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if err := h.HandlePushWebhook(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	body := `{"type":14,"tts_notification_id":"n-1","shop_id":"7495","timestamp":1733740000,"data":{"conversation_id":"abc"}}`

	t.Run("POST missing Authorization header returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tokopedia/webhook", strings.NewReader(body))
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if err := h.HandlePushWebhook(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("POST invalid signature returns 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tokopedia/webhook", strings.NewReader(body))
		req.Header.Set("Authorization", "deadbeef")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if err := h.HandlePushWebhook(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})

	t.Run("POST valid HMAC-SHA256 signature returns 200", func(t *testing.T) {
		sig := pkgTikTok.GenerateWebhookSignature(cfg.TikTokAppKey, cfg.TikTokAppSecret, []byte(body))
		req := httptest.NewRequest(http.MethodPost, "/api/v1/tokopedia/webhook", strings.NewReader(body))
		req.Header.Set("Authorization", sig)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if err := h.HandlePushWebhook(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d (body: %s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("CronSync rejects wrong CRON_SECRET with 401", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tokopedia/cron-sync", nil)
		req.Header.Set("Authorization", "Bearer wrong_secret")
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		if err := h.HandleCronSync(c); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d", rec.Code)
		}
	})
}
