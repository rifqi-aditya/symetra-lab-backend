package tiktok

import (
	"errors"
	"net/http"
	"net/url"
	"time"
)

const (
	// AuthBaseURL dipakai untuk tukar auth_code & refresh token.
	AuthBaseURL = "https://auth.tiktok-shops.com"
	// OpenAPIBaseURL dipakai untuk semua endpoint bisnis (shops, orders, products, ...).
	OpenAPIBaseURL = "https://open-api.tiktokglobalshop.com"
)

// Client menyimpan kredensial app dan HTTP client untuk TikTok Shop Partner API
// (termasuk toko Tokopedia yang sudah termigrasi).
type Client struct {
	AppKey         string
	AppSecret      string
	RedirectURL    string
	AuthBaseURL    string
	OpenAPIBaseURL string
	HTTPClient     *http.Client
}

func NewClient(appKey, appSecret, redirectURL string) *Client {
	return &Client{
		AppKey:         appKey,
		AppSecret:      appSecret,
		RedirectURL:    redirectURL,
		AuthBaseURL:    AuthBaseURL,
		OpenAPIBaseURL: OpenAPIBaseURL,
		HTTPClient:     &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) Configured() bool {
	return c != nil && c.AppKey != "" && c.AppSecret != ""
}

// sanitizeErr membuang URL dari error transport. Endpoint token membawa app_secret di
// query string, sehingga *url.Error bawaan Go akan membocorkannya ke log/response.
func sanitizeErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
