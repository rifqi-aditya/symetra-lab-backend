package tiktok

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strings"
)

// GenerateSign menghitung signature request TikTok Shop Partner API (HMAC-SHA256).
//
// Algoritma (sesuai dokumentasi "Sign Your API Request"):
//  1. Ambil semua query param kecuali "sign" dan "access_token", urutkan berdasarkan nama (abjad).
//  2. Gabungkan sebagai {key}{value} tanpa pemisah.
//  3. Awali dengan path request (contoh: /order/202309/orders/search).
//  4. Jika ada body (bukan multipart), tambahkan body mentah di akhir.
//  5. Bungkus string dengan app_secret di awal dan akhir.
//  6. HMAC-SHA256 dengan kunci app_secret, hasil hex.
func GenerateSign(path string, query url.Values, body []byte, appSecret string) string {
	keys := make([]string, 0, len(query))
	for k := range query {
		if k == "sign" || k == "access_token" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	sb.WriteString(path)
	for _, k := range keys {
		sb.WriteString(k)
		sb.WriteString(query.Get(k))
	}
	if len(body) > 0 {
		sb.Write(body)
	}

	base := appSecret + sb.String() + appSecret

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write([]byte(base))
	return hex.EncodeToString(mac.Sum(nil))
}
