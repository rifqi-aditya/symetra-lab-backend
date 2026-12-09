package tiktok

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// OrderPayment memetakan ringkasan pembayaran pada response TikTok Shop Order API (202309).
// TikTok mengirim semua nominal sebagai string desimal (misal "45000").
type OrderPayment struct {
	Currency                  string `json:"currency"`
	SubTotal                  string `json:"sub_total"`
	TotalAmount               string `json:"total_amount"`
	OriginalTotalProductPrice string `json:"original_total_product_price"`
	SellerDiscount            string `json:"seller_discount"`
	PlatformDiscount          string `json:"platform_discount"`
	ShippingFee               string `json:"shipping_fee"`
}

// OrderRecipient memetakan informasi penerima/pembeli.
type OrderRecipient struct {
	Name string `json:"name"`
}

// OrderLineItem memetakan satu baris item dalam pesanan TikTok Shop.
// Catatan: TikTok sering memecah qty > 1 menjadi beberapa line_items dengan sku_id sama.
type OrderLineItem struct {
	ID            string `json:"id"`
	ProductID     string `json:"product_id"`
	ProductName   string `json:"product_name"`
	SkuID         string `json:"sku_id"`
	SkuName       string `json:"sku_name"`
	SellerSKU     string `json:"seller_sku"`
	SalePrice     string `json:"sale_price"`
	OriginalPrice string `json:"original_price"`
	Currency      string `json:"currency"`
	DisplayStatus string `json:"display_status"`
}

// Order memetakan satu pesanan dari POST /order/202309/orders/search.
type Order struct {
	ID               string          `json:"id"`
	Status           string          `json:"status"`
	CreateTime       int64           `json:"create_time"`
	UpdateTime       int64           `json:"update_time"`
	PaidTime         int64           `json:"paid_time"`
	RTSSLATime       int64           `json:"rts_sla_time"`
	UserID           string          `json:"user_id"`
	BuyerMessage     string          `json:"buyer_message"`
	CancelReason     string          `json:"cancel_reason"`
	ShippingProvider string          `json:"shipping_provider"`
	TrackingNumber   string          `json:"tracking_number"`
	Payment          OrderPayment    `json:"payment"`
	RecipientAddress *OrderRecipient `json:"recipient_address"`
	LineItems        []OrderLineItem `json:"line_items"`
}

type orderSearchRequest struct {
	CreateTimeGE int64 `json:"create_time_ge,omitempty"`
	CreateTimeLT int64 `json:"create_time_lt,omitempty"`
}

type orderSearchEnvelope struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		TotalCount    int     `json:"total_count"`
		NextPageToken string  `json:"next_page_token"`
		Orders        []Order `json:"orders"`
	} `json:"data"`
}

// SearchOrders mengambil seluruh pesanan dalam rentang waktu [from, to) dengan pagination otomatis.
func (c *Client) SearchOrders(accessToken, shopCipher string, from, to time.Time) ([]Order, error) {
	const path = "/order/202309/orders/search"

	reqBody := orderSearchRequest{
		CreateTimeGE: from.Unix(),
		CreateTimeLT: to.Unix(),
	}
	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("gagal marshal request order TikTok: %w", err)
	}

	var all []Order
	pageToken := ""

	for page := 0; page < 20; page++ {
		q := url.Values{}
		q.Set("app_key", c.AppKey)
		q.Set("timestamp", strconv.FormatInt(time.Now().Unix(), 10))
		q.Set("shop_cipher", shopCipher)
		q.Set("page_size", "50")
		q.Set("sort_field", "create_time")
		q.Set("sort_order", "DESC")
		if pageToken != "" {
			q.Set("page_token", pageToken)
		}
		q.Set("sign", GenerateSign(path, q, bodyBytes, c.AppSecret))

		req, err := http.NewRequest(http.MethodPost, c.OpenAPIBaseURL+path+"?"+q.Encode(), bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, fmt.Errorf("gagal membuat request order TikTok: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-tts-access-token", accessToken)

		resp, err := c.HTTPClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("gagal request order TikTok: %w", sanitizeErr(err))
		}
		raw, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("gagal membaca response order TikTok: %w", readErr)
		}

		var env orderSearchEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, fmt.Errorf("gagal parse JSON order TikTok (HTTP %d): %w", resp.StatusCode, err)
		}
		if env.Code != 0 {
			return nil, fmt.Errorf("error order TikTok [%d]: %s (request_id: %s)", env.Code, env.Message, env.RequestID)
		}

		all = append(all, env.Data.Orders...)
		if env.Data.NextPageToken == "" || len(env.Data.Orders) == 0 {
			break
		}
		pageToken = env.Data.NextPageToken
	}

	return all, nil
}

// GetOrdersByIDs mengambil detail 1..50 pesanan sekaligus berdasarkan order_id
// melalui GET /order/202309/orders?ids=... (jauh lebih cepat untuk webhook real-time & cron pending).
func (c *Client) GetOrdersByIDs(accessToken, shopCipher string, orderIDs []string) ([]Order, error) {
	const path = "/order/202309/orders"
	if len(orderIDs) == 0 {
		return nil, nil
	}

	var all []Order
	const batchSize = 50
	for start := 0; start < len(orderIDs); start += batchSize {
		end := start + batchSize
		if end > len(orderIDs) {
			end = len(orderIDs)
		}
		batch := orderIDs[start:end]

		q := url.Values{}
		q.Set("app_key", c.AppKey)
		q.Set("timestamp", strconv.FormatInt(time.Now().Unix(), 10))
		q.Set("shop_cipher", shopCipher)
		q.Set("ids", strings.Join(batch, ","))
		q.Set("sign", GenerateSign(path, q, nil, c.AppSecret))

		req, err := http.NewRequest(http.MethodGet, c.OpenAPIBaseURL+path+"?"+q.Encode(), nil)
		if err != nil {
			return nil, fmt.Errorf("gagal membuat request detail order TikTok: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-tts-access-token", accessToken)

		resp, err := c.HTTPClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("gagal request detail order TikTok: %w", sanitizeErr(err))
		}
		raw, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("gagal membaca response detail order TikTok: %w", readErr)
		}

		var env orderSearchEnvelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, fmt.Errorf("gagal parse JSON detail order TikTok (HTTP %d): %w", resp.StatusCode, err)
		}
		if env.Code != 0 {
			return nil, fmt.Errorf("error detail order TikTok [%d]: %s (request_id: %s)", env.Code, env.Message, env.RequestID)
		}
		all = append(all, env.Data.Orders...)
	}

	return all, nil
}

// ParseAmount mengubah string nominal TikTok menjadi float64 secara aman.
func ParseAmount(v string) float64 {
	if v == "" {
		return 0
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0
	}
	return f
}
