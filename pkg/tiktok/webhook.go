package tiktok

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

// Konstanta tipe webhook resmi TikTok Shop / Tokopedia Partner Center.
const (
	WebhookTypeOrderStatusChange        = 1
	WebhookTypeCancellationStatusChange = 11
	WebhookTypeReturnStatusChange       = 12
)

// WebhookPushPayload memetakan body JSON notifikasi push dari TikTok Shop Partner Center.
// Field data bervariasi per event type (1, 11, 12), sehingga disimpan sebagai json.RawMessage
// lalu diekstrak dengan helper ExtractOrderEvent().
type WebhookPushPayload struct {
	Type              int             `json:"type"`
	TTSNotificationID string          `json:"tts_notification_id"`
	ShopID            string          `json:"shop_id"`
	Timestamp         int64           `json:"timestamp"`
	Data              json.RawMessage `json:"data"`
}

// WebhookOrderData menampung field umum yang relevan dari event order/cancel/return.
type WebhookOrderData struct {
	OrderID      string `json:"order_id"`
	OrderStatus  string `json:"order_status"`
	CancelID     string `json:"cancel_id"`
	CancelStatus string `json:"cancel_status"`
	ReturnID     string `json:"return_id"`
	ReturnStatus string `json:"return_status"`
	UpdateTime   int64  `json:"update_time"`
}

// ExtractOrderData mengekstrak informasi order dari field data webhook.
func (p *WebhookPushPayload) ExtractOrderData() WebhookOrderData {
	var d WebhookOrderData
	if len(p.Data) > 0 {
		_ = json.Unmarshal(p.Data, &d)
	}
	return d
}

// IsOrderRelatedEvent mengembalikan true jika event perlu memicu sinkronisasi order.
func (p *WebhookPushPayload) IsOrderRelatedEvent() bool {
	switch p.Type {
	case WebhookTypeOrderStatusChange,
		WebhookTypeCancellationStatusChange,
		WebhookTypeReturnStatusChange:
		return true
	default:
		return false
	}
}

// GenerateWebhookSignature menghitung HMAC-SHA256 sesuai spesifikasi TikTok Shop Webhook:
//
//	signature = lowercase_hex(HMAC-SHA256(key=app_secret, message=app_key + raw_body))
func GenerateWebhookSignature(appKey, appSecret string, rawBody []byte) string {
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write([]byte(appKey))
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookSignature memverifikasi header Authorization webhook TikTok Shop secara constant-time.
func VerifyWebhookSignature(appKey, appSecret, authHeader string, rawBody []byte) bool {
	if appKey == "" || appSecret == "" || authHeader == "" {
		return false
	}
	sig := strings.TrimSpace(authHeader)
	// Antisipasi jika ada proxy/tester yang menyertakan prefix "Bearer "
	if len(sig) > 7 && strings.EqualFold(sig[:7], "Bearer ") {
		sig = strings.TrimSpace(sig[7:])
	}
	expected := GenerateWebhookSignature(appKey, appSecret, rawBody)
	return hmac.Equal([]byte(strings.ToLower(sig)), []byte(expected))
}
