package handler

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/labstack/echo/v4"

	"symetra-lab-backend-v2/config"
	"symetra-lab-backend-v2/internal/delivery/http/dto"
	tiktokUC "symetra-lab-backend-v2/internal/usecase/tiktok"
)

type TikTokHandler struct {
	cfg *config.Config
	uc  *tiktokUC.TikTokUseCases
}

func NewTikTokHandler(cfg *config.Config, uc *tiktokUC.TikTokUseCases) *TikTokHandler {
	return &TikTokHandler{cfg: cfg, uc: uc}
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
