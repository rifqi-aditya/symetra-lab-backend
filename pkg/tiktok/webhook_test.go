package tiktok

import (
	"encoding/json"
	"testing"
)

func TestVerifyWebhookSignature(t *testing.T) {
	appKey := "6abc123def"
	appSecret := "super_secret_key_999"
	rawBody := []byte(`{"type":1,"tts_notification_id":"notif-1","shop_id":"7495123","timestamp":1733740000,"data":{"order_id":"587666106731890212","order_status":"COMPLETED"}}`)

	sig := GenerateWebhookSignature(appKey, appSecret, rawBody)
	if !VerifyWebhookSignature(appKey, appSecret, sig, rawBody) {
		t.Fatalf("expected valid signature %q to pass verification", sig)
	}
	if !VerifyWebhookSignature(appKey, appSecret, "Bearer "+sig, rawBody) {
		t.Fatalf("expected Bearer-prefixed signature to pass verification")
	}
	if VerifyWebhookSignature(appKey, appSecret, "invalid_hex", rawBody) {
		t.Fatalf("expected invalid signature to fail")
	}
	if VerifyWebhookSignature(appKey, "wrong_secret", sig, rawBody) {
		t.Fatalf("expected wrong secret to fail")
	}
	if VerifyWebhookSignature(appKey, appSecret, "", rawBody) {
		t.Fatalf("expected empty header to fail")
	}
}

func TestWebhookPayloadExtractOrderData(t *testing.T) {
	raw := []byte(`{"type":11,"tts_notification_id":"n-11","shop_id":"7495123","timestamp":1733740001,"data":{"order_id":"587666106731890212","cancel_id":"c-1","cancel_status":"CANCELLATION_REQUEST_COMPLETE"}}`)
	var p WebhookPushPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}
	if !p.IsOrderRelatedEvent() {
		t.Fatalf("expected type 11 to be order-related")
	}
	d := p.ExtractOrderData()
	if d.OrderID != "587666106731890212" {
		t.Fatalf("unexpected order_id: %q", d.OrderID)
	}
	if d.CancelStatus != "CANCELLATION_REQUEST_COMPLETE" {
		t.Fatalf("unexpected cancel_status: %q", d.CancelStatus)
	}
}
