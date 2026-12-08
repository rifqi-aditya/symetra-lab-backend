package tiktok

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearchOrders_PaginationAndSign(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/order/202309/orders/search" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.Header.Get("x-tts-access-token") != "tok-123" {
			t.Fatalf("missing access token header")
		}
		if r.URL.Query().Get("shop_cipher") != "CIPHER_1" {
			t.Fatalf("missing shop_cipher")
		}
		if r.URL.Query().Get("sign") == "" {
			t.Fatalf("missing sign")
		}

		resp := map[string]interface{}{
			"code":    0,
			"message": "Success",
			"data": map[string]interface{}{
				"total_count":     2,
				"next_page_token": "",
				"orders": []map[string]interface{}{
					{
						"id":     "5770000000000000001",
						"status": "COMPLETED",
						"payment": map[string]string{
							"sub_total":    "50000",
							"total_amount": "50000",
						},
						"line_items": []map[string]string{
							{"id": "1", "product_id": "17290001", "sku_id": "17290002", "seller_sku": "SKU-A", "sale_price": "25000"},
							{"id": "2", "product_id": "17290001", "sku_id": "17290002", "seller_sku": "SKU-A", "sale_price": "25000"},
						},
					},
				},
			},
		}
		if calls == 1 {
			resp["data"].(map[string]interface{})["next_page_token"] = "page2"
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	c := NewClient("appkey", "secret", "")
	c.OpenAPIBaseURL = srv.URL

	orders, err := c.SearchOrders("tok-123", "CIPHER_1", time.Now().Add(-24*time.Hour), time.Now())
	if err != nil {
		t.Fatalf("SearchOrders failed: %v", err)
	}
	if calls != 2 || len(orders) != 2 {
		t.Fatalf("expected 2 pages / 2 orders, got calls=%d orders=%d", calls, len(orders))
	}
	if ParseAmount(orders[0].Payment.SubTotal) != 50000 {
		t.Fatalf("unexpected subtotal: %s", orders[0].Payment.SubTotal)
	}
}
