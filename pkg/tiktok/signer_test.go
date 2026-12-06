package tiktok

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"testing"
)

func TestGenerateSign_ExcludesSignAndAccessTokenAndSortsKeys(t *testing.T) {
	secret := "s3cret"
	path := "/order/202309/orders/search"
	body := []byte(`{"page_size":10}`)

	q := url.Values{}
	q.Set("timestamp", "1700000000")
	q.Set("app_key", "key123")
	q.Set("shop_cipher", "ROW_abc")
	q.Set("sign", "ignored")
	q.Set("access_token", "ignored")

	// Susunan manual sesuai spesifikasi: secret + path + sorted(k+v) + body + secret
	base := secret + path + "app_key" + "key123" + "shop_cipher" + "ROW_abc" + "timestamp" + "1700000000" + string(body) + secret
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(base))
	want := hex.EncodeToString(mac.Sum(nil))

	if got := GenerateSign(path, q, body, secret); got != want {
		t.Fatalf("sign mismatch: got %s want %s", got, want)
	}
}

func TestGenerateSign_NoBody(t *testing.T) {
	q := url.Values{}
	q.Set("app_key", "k")
	q.Set("timestamp", "1")
	a := GenerateSign("/authorization/202309/shops", q, nil, "x")
	b := GenerateSign("/authorization/202309/shops", q, []byte{}, "x")
	if a != b || len(a) != 64 {
		t.Fatalf("unexpected sign: %s / %s", a, b)
	}
}

func TestToTime_AbsoluteVsRelative(t *testing.T) {
	if got := toTime(1893456000).Unix(); got != 1893456000 {
		t.Fatalf("absolute timestamp not preserved: %d", got)
	}
}
