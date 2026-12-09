package handler

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"

	"symetra-lab-backend-v2/config"
	"symetra-lab-backend-v2/internal/delivery/http/dto"
	credUC "symetra-lab-backend-v2/internal/usecase/marketplacecred"
	tiktokUC "symetra-lab-backend-v2/internal/usecase/tiktok"
	pkgTikTok "symetra-lab-backend-v2/pkg/tiktok"
)

type TikTokHandler struct {
	cfg    *config.Config
	uc     *tiktokUC.TikTokUseCases
	credUC *credUC.UseCase
}

func NewTikTokHandler(cfg *config.Config, uc *tiktokUC.TikTokUseCases, cUC *credUC.UseCase) *TikTokHandler {
	return &TikTokHandler{cfg: cfg, uc: uc, credUC: cUC}
}

// HandleCallback adalah Redirect URL OAuth TikTok Shop (publik, tanpa JWT).
// TikTok mengirim: ?code=...&app_key=...&locale=...&shop_region=... (tanpa shop_id).
func (h *TikTokHandler) HandleCallback(c echo.Context) error {
	code := c.QueryParam("code")
	if code == "" {
		code = c.QueryParam("auth_code")
	}
	errMsg := c.QueryParam("error_description")
	if errMsg == "" {
		errMsg = c.QueryParam("error")
	}
	format := c.QueryParam("format") // "json" -> balas JSON, bukan redirect (untuk uji manual)

	feURL := "http://localhost:5173"
	if h.cfg != nil && h.cfg.FrontendURL != "" {
		feURL = strings.TrimRight(h.cfg.FrontendURL, "/")
	}
	targetBase := fmt.Sprintf("%s/marketplace", feURL)

	fail := func(status int, title, detail string) error {
		if format == "json" {
			return c.JSON(status, dto.Fail(title, detail))
		}
		return c.Redirect(http.StatusTemporaryRedirect,
			fmt.Sprintf("%s?platform=tokopedia&status=error&message=%s", targetBase, url.QueryEscape(detail)))
	}

	if errMsg != "" {
		return fail(http.StatusBadRequest, "TikTok Shop authorization error", errMsg)
	}
	if code == "" {
		return fail(http.StatusBadRequest, "Invalid callback parameters", "Kode otorisasi tidak ditemukan")
	}

	shops, err := h.uc.HandleCallback(c.Request().Context(), code)
	if err != nil {
		return fail(http.StatusBadRequest, "Failed to exchange token", err.Error())
	}

	if format == "json" {
		resp := make([]dto.TikTokShopResponse, len(shops))
		for i, s := range shops {
			resp[i] = dto.ToTikTokShopResponse(s)
		}
		return c.JSON(http.StatusOK, dto.Success(resp))
	}
	return c.Redirect(http.StatusTemporaryRedirect,
		fmt.Sprintf("%s?platform=tokopedia&status=success&shop_id=%s", targetBase, url.QueryEscape(shops[0].ShopID())))
}

func (h *TikTokHandler) ListShops(c echo.Context) error {
	shops, err := h.uc.ListShops(c.Request().Context())
	if err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Failed to list shops", err.Error()))
	}
	resp := make([]dto.TikTokShopResponse, len(shops))
	for i, s := range shops {
		resp[i] = dto.ToTikTokShopResponse(s)
	}
	return c.JSON(http.StatusOK, dto.Success(resp))
}

func (h *TikTokHandler) RefreshToken(c echo.Context) error {
	shop, err := h.uc.RefreshToken(c.Request().Context(), c.Param("shop_id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to refresh token", err.Error()))
	}
	return c.JSON(http.StatusOK, dto.Success(dto.ToTikTokShopResponse(shop)))
}

func (h *TikTokHandler) SyncOrders(c echo.Context) error {
	days := 30
	if dStr := c.QueryParam("days"); dStr != "" {
		if d, err := strconv.Atoi(dStr); err == nil && d > 0 {
			days = d
		}
	}

	count, err := h.uc.SyncOrders(c.Request().Context(), c.Param("shop_id"), days)
	if err != nil {
		return c.JSON(http.StatusBadRequest, dto.Fail("Failed to sync Tokopedia orders", err.Error()))
	}
	return c.JSON(http.StatusOK, dto.Success(map[string]interface{}{
		"synced_count": count,
		"days":         days,
		"message":      fmt.Sprintf("Berhasil menyinkronkan %d pesanan Tokopedia.", count),
	}))
}

// HandlePushWebhook menerima notifikasi push HTTP GET/POST dari TikTok Shop / Tokopedia Partner Center.
// Mendukung event ORDER_STATUS_CHANGE (type=1), CANCELLATION_STATUS_CHANGE (type=11), dan RETURN_STATUS_CHANGE (type=12).
func (h *TikTokHandler) HandlePushWebhook(c echo.Context) error {
	req := c.Request()

	// 1. Dukung HTTP GET untuk healthcheck / liveness test
	if req.Method == http.MethodGet {
		return c.JSON(http.StatusOK, map[string]string{
			"status":  "success",
			"message": "Tokopedia / TikTok Shop webhook endpoint is active",
		})
	}

	rawBody, err := io.ReadAll(req.Body)
	if err != nil {
		log.Printf("[TikTok Webhook] Error reading body: %v", err)
		return c.JSON(http.StatusOK, map[string]string{"status": "error_reading_body"})
	}

	// Handshake / ping body kosong
	if len(rawBody) == 0 {
		return c.JSON(http.StatusOK, map[string]string{
			"status":  "success",
			"message": "Endpoint handshake verified",
		})
	}

	// 2. Verifikasi Signature HMAC-SHA256 (Authorization header = HMAC-SHA256(app_key + raw_body, app_secret))
	authHeader := req.Header.Get("Authorization")
	if authHeader == "" {
		authHeader = req.Header.Get("X-Tts-Signature")
	}

	var candidates []credUC.TikTokWebhookCredential
	if h.credUC != nil {
		candidates = h.credUC.GetTikTokWebhookCredentials(req.Context())
	} else if h.cfg != nil && h.cfg.TikTokAppKey != "" && h.cfg.TikTokAppSecret != "" {
		candidates = []credUC.TikTokWebhookCredential{
			{AppKey: h.cfg.TikTokAppKey, AppSecret: h.cfg.TikTokAppSecret},
		}
	}

	if len(candidates) > 0 {
		if authHeader == "" {
			log.Printf("[TikTok Webhook] REJECTED: Missing signature header")
			return c.JSON(http.StatusUnauthorized, map[string]string{
				"status":  "unauthorized",
				"message": "Missing webhook signature header",
			})
		}

		valid := false
		for _, cred := range candidates {
			if pkgTikTok.VerifyWebhookSignature(cred.AppKey, cred.AppSecret, authHeader, rawBody) {
				valid = true
				break
			}
		}
		if !valid {
			log.Printf("[TikTok Webhook] REJECTED: Invalid signature (tested %d credential pairs)", len(candidates))
			return c.JSON(http.StatusUnauthorized, map[string]string{
				"status":  "unauthorized",
				"message": "Invalid webhook signature",
			})
		}
	} else {
		log.Printf("[TikTok Webhook] WARNING: No TikTok app_key/app_secret configured in DB or ENV")
	}

	// 3. Parse payload
	var push pkgTikTok.WebhookPushPayload
	if err := json.Unmarshal(rawBody, &push); err != nil {
		log.Printf("[TikTok Webhook] Non-standard payload or test ping: %v", err)
		return c.JSON(http.StatusOK, map[string]string{"status": "received"})
	}

	orderData := push.ExtractOrderData()
	log.Printf("[TikTok Webhook] Received type=%d, notif_id=%s, shop_id=%s, order_id=%s, status=%s",
		push.Type, push.TTSNotificationID, push.ShopID, orderData.OrderID, orderData.OrderStatus)

	if (push.IsOrderRelatedEvent() || orderData.OrderID != "") && orderData.OrderID != "" && h.uc != nil {
		updated, err := h.uc.HandleWebhookOrderEvent(req.Context(), push.ShopID, orderData.OrderID)
		if err != nil {
			log.Printf("[TikTok Webhook] Error syncing order %s: %v", orderData.OrderID, err)
			// Tetap balas 200 OK agar TikTok tidak melakukan retry storm 72 jam
			return c.JSON(http.StatusOK, map[string]interface{}{
				"status":   "error_processing",
				"order_id": orderData.OrderID,
				"message":  err.Error(),
			})
		}
		if updated == nil {
			return c.JSON(http.StatusOK, map[string]interface{}{
				"status":   "ignored",
				"order_id": orderData.OrderID,
			})
		}
		return c.JSON(http.StatusOK, map[string]interface{}{
			"status":   "success",
			"type":     push.Type,
			"order_id": orderData.OrderID,
		})
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"status": "ignored",
		"type":   push.Type,
	})
}

// HandleCronSync menjalankan auto-sync cepat (1-3 detik) untuk mengecek pencairan dana (settlement)
// pesanan Tokopedia yang masih UNPAID + pesanan 3 hari terakhir.
// Diamankan dengan Authorization: Bearer <CRON_SECRET> jika CRON_SECRET diset di ENV.
func (h *TikTokHandler) HandleCronSync(c echo.Context) error {
	if h.cfg != nil && h.cfg.CronSecret != "" {
		expected := "Bearer " + h.cfg.CronSecret
		provided := c.Request().Header.Get("Authorization")
		if len(provided) != len(expected) || subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) != 1 {
			return c.JSON(http.StatusUnauthorized, dto.Fail("Unauthorized", "Invalid cron secret"))
		}
	}

	if h.uc == nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Service unavailable", "TikTok usecase not initialized"))
	}

	res, err := h.uc.SyncPendingSettlements(c.Request().Context(), c.QueryParam("shop_id"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, dto.Fail("Cron sync failed", err.Error()))
	}
	return c.JSON(http.StatusOK, dto.Success(res))
}
