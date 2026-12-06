package tiktok

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// TokenData adalah isi "data" dari endpoint token/get dan token/refresh.
type TokenData struct {
	AccessToken          string   `json:"access_token"`
	AccessTokenExpireIn  int64    `json:"access_token_expire_in"`  // unix timestamp (detik)
	RefreshToken         string   `json:"refresh_token"`
	RefreshTokenExpireIn int64    `json:"refresh_token_expire_in"` // unix timestamp (detik)
	OpenID               string   `json:"open_id"`
	SellerName           string   `json:"seller_name"`
	SellerBaseRegion     string   `json:"seller_base_region"`
	UserType             int      `json:"user_type"`
	GrantedScopes        []string `json:"granted_scopes"`
}

// AccessExpiresAt mengubah nilai expire TikTok menjadi time.Time.
// TikTok mengirim unix timestamp absolut; nilai kecil diperlakukan sebagai durasi relatif.
func (t *TokenData) AccessExpiresAt() time.Time  { return toTime(t.AccessTokenExpireIn) }
func (t *TokenData) RefreshExpiresAt() time.Time { return toTime(t.RefreshTokenExpireIn) }

func toTime(v int64) time.Time {
	if v > 1_000_000_000 {
		return time.Unix(v, 0)
	}
	return time.Now().Add(time.Duration(v) * time.Second)
}

type tokenEnvelope struct {
	Code      int       `json:"code"`
	Message   string    `json:"message"`
	RequestID string    `json:"request_id"`
	Data      TokenData `json:"data"`
}

// AuthorizedShop adalah satu toko pada response Get Authorized Shops.
type AuthorizedShop struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Region     string `json:"region"`
	SellerType string `json:"seller_type"`
	Cipher     string `json:"cipher"`
	Code       string `json:"code"`
}

type shopsEnvelope struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		Shops []AuthorizedShop `json:"shops"`
	} `json:"data"`
}

// GetAccessToken menukar auth_code (parameter `code` pada redirect) menjadi token.
func (c *Client) GetAccessToken(authCode string) (*TokenData, error) {
	q := url.Values{}
	q.Set("app_key", c.AppKey)
	q.Set("app_secret", c.AppSecret)
	q.Set("auth_code", authCode)
	q.Set("grant_type", "authorized_code")
	return c.callTokenEndpoint("/api/v2/token/get", q)
}

// RefreshAccessToken memperbarui access token memakai refresh token.
func (c *Client) RefreshAccessToken(refreshToken string) (*TokenData, error) {
	q := url.Values{}
	q.Set("app_key", c.AppKey)
	q.Set("app_secret", c.AppSecret)
	q.Set("refresh_token", refreshToken)
	q.Set("grant_type", "refresh_token")
	return c.callTokenEndpoint("/api/v2/token/refresh", q)
}

func (c *Client) callTokenEndpoint(path string, q url.Values) (*TokenData, error) {
	endpoint := c.AuthBaseURL + path + "?" + q.Encode()

	resp, err := c.HTTPClient.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("gagal request ke TikTok Shop: %w", sanitizeErr(err))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca response TikTok Shop: %w", err)
	}

	var env tokenEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("gagal parse JSON TikTok Shop (HTTP %d): %w", resp.StatusCode, err)
	}
	if env.Code != 0 {
		return nil, fmt.Errorf("error dari TikTok Shop [%d]: %s (request_id: %s)", env.Code, env.Message, env.RequestID)
	}
	if env.Data.AccessToken == "" {
		return nil, fmt.Errorf("data token TikTok Shop kosong (request_id: %s)", env.RequestID)
	}
	return &env.Data, nil
}

// GetAuthorizedShops mengambil daftar toko yang sudah memberi otorisasi (termasuk shop_cipher).
func (c *Client) GetAuthorizedShops(accessToken string) ([]AuthorizedShop, error) {
	const path = "/authorization/202309/shops"

	q := url.Values{}
	q.Set("app_key", c.AppKey)
	q.Set("timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	q.Set("sign", GenerateSign(path, q, nil, c.AppSecret))

	req, err := http.NewRequest(http.MethodGet, c.OpenAPIBaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tts-access-token", accessToken)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gagal request ke TikTok Shop: %w", sanitizeErr(err))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("gagal membaca response TikTok Shop: %w", err)
	}

	var env shopsEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("gagal parse JSON TikTok Shop (HTTP %d): %w", resp.StatusCode, err)
	}
	if env.Code != 0 {
		return nil, fmt.Errorf("error dari TikTok Shop [%d]: %s (request_id: %s)", env.Code, env.Message, env.RequestID)
	}
	return env.Data.Shops, nil
}
