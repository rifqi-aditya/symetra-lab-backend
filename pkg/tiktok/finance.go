package tiktok

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// OrderSettlement menyimpan ringkasan & rincian potongan biaya 1-per-1 dari
// TikTok Shop Finance API v202501 (GET /finance/202501/orders/{order_id}/statement_transactions).
// Semua nilai fee/pajak sudah dinormalisasi menjadi angka positif.
type OrderSettlement struct {
	StatementID        string
	RevenueAmount      float64
	SettlementAmount   float64
	TotalChannelFee    float64
	CommissionFee      float64 // fee.platform_commission_amount
	ServiceFee         float64 // fee.dynamic_commission_amount (+ sisa biaya layanan lain jika ada)
	ShippingServiceFee float64 // shipping_cost_breakdown.logistics_service_fee
	OrderProcessingFee float64 // fee.vn_fix_infrastructure_fee
	TransactionFee     float64 // fee.transaction_fee_amount
	TaxAmount          float64 // tax.article_22_income_tax_withheld
	SellerDiscount     float64 // revenue_breakdown.seller_discount_amount
	IsSettled          bool
}

type finance202501Envelope struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		OrderID            string `json:"order_id"`
		RevenueAmount      string `json:"revenue_amount"`
		FeeAndTaxAmount    string `json:"fee_and_tax_amount"`
		ShippingCostAmount string `json:"shipping_cost_amount"`
		SettlementAmount   string `json:"settlement_amount"`
		TotalCount         int    `json:"total_count"`
		SkuTransactions    []struct {
			StatementID     string `json:"statement_id"`
			FeeTaxBreakdown struct {
				Fee struct {
					PlatformCommissionAmount string `json:"platform_commission_amount"`
					DynamicCommissionAmount  string `json:"dynamic_commission_amount"`
					VnFixInfrastructureFee   string `json:"vn_fix_infrastructure_fee"`
					TransactionFeeAmount     string `json:"transaction_fee_amount"`
				} `json:"fee"`
				Tax struct {
					Article22IncomeTaxWithheld string `json:"article_22_income_tax_withheld"`
				} `json:"tax"`
			} `json:"fee_tax_breakdown"`
			ShippingCostBreakdown struct {
				LogisticsServiceFee string `json:"logistics_service_fee"`
			} `json:"shipping_cost_breakdown"`
			RevenueBreakdown struct {
				SellerDiscountAmount string `json:"seller_discount_amount"`
			} `json:"revenue_breakdown"`
		} `json:"sku_transactions"`
	} `json:"data"`
}

// GetOrderStatementTransactionsRaw memanggil GET /finance/202501/orders/{order_id}/statement_transactions
// (versi terbaru yang menggantikan 202309) dan mengembalikan body JSON mentah.
func (c *Client) GetOrderStatementTransactionsRaw(accessToken, shopCipher, orderID string) ([]byte, int, error) {
	path := fmt.Sprintf("/finance/202501/orders/%s/statement_transactions", orderID)

	q := url.Values{}
	q.Set("app_key", c.AppKey)
	q.Set("timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	q.Set("shop_cipher", shopCipher)
	q.Set("sign", GenerateSign(path, q, nil, c.AppSecret))

	req, err := http.NewRequest(http.MethodGet, c.OpenAPIBaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal membuat request finance TikTok: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tts-access-token", accessToken)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal request finance TikTok: %w", sanitizeErr(err))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("gagal membaca response finance TikTok: %w", err)
	}
	return raw, resp.StatusCode, nil
}

// GetOrderSettlement mengambil rincian settlement & potongan biaya 1-per-1 untuk 1 order.
// Mengembalikan (nil, nil) jika order belum memiliki transaksi settlement.
func (c *Client) GetOrderSettlement(accessToken, shopCipher, orderID string) (*OrderSettlement, error) {
	raw, status, err := c.GetOrderStatementTransactionsRaw(accessToken, shopCipher, orderID)
	if err != nil {
		return nil, err
	}

	var env finance202501Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("gagal parse JSON finance TikTok (HTTP %d): %w", status, err)
	}
	if env.Code != 0 {
		return nil, fmt.Errorf("error finance TikTok [%d]: %s (request_id: %s)", env.Code, env.Message, env.RequestID)
	}
	if len(env.Data.SkuTransactions) == 0 && ParseAmount(env.Data.SettlementAmount) == 0 {
		return nil, nil
	}

	res := &OrderSettlement{
		RevenueAmount:    ParseAmount(env.Data.RevenueAmount),
		SettlementAmount: ParseAmount(env.Data.SettlementAmount),
		TotalChannelFee:  math.Abs(ParseAmount(env.Data.FeeAndTaxAmount)) + math.Abs(ParseAmount(env.Data.ShippingCostAmount)),
	}

	for _, st := range env.Data.SkuTransactions {
		if st.StatementID != "" {
			res.StatementID = st.StatementID
			res.IsSettled = true
		}
		res.CommissionFee += math.Abs(ParseAmount(st.FeeTaxBreakdown.Fee.PlatformCommissionAmount))
		res.ServiceFee += math.Abs(ParseAmount(st.FeeTaxBreakdown.Fee.DynamicCommissionAmount))
		res.OrderProcessingFee += math.Abs(ParseAmount(st.FeeTaxBreakdown.Fee.VnFixInfrastructureFee))
		res.TransactionFee += math.Abs(ParseAmount(st.FeeTaxBreakdown.Fee.TransactionFeeAmount))
		res.TaxAmount += math.Abs(ParseAmount(st.FeeTaxBreakdown.Tax.Article22IncomeTaxWithheld))
		res.ShippingServiceFee += math.Abs(ParseAmount(st.ShippingCostBreakdown.LogisticsServiceFee))
		res.SellerDiscount += math.Abs(ParseAmount(st.RevenueBreakdown.SellerDiscountAmount))
	}

	// Safeguard: jika ada biaya layanan tambahan lain di luar 6 komponen utama,
	// masukkan selisihnya ke ServiceFee agar total rincian selalu sama dengan TotalChannelFee.
	knownSum := res.CommissionFee + res.ServiceFee + res.ShippingServiceFee +
		res.OrderProcessingFee + res.TransactionFee + res.TaxAmount
	if diff := res.TotalChannelFee - knownSum; diff > 0.5 {
		res.ServiceFee += math.Round(diff*100) / 100
	}

	return res, nil
}

// GetUnsettledTransactionsRaw memanggil GET /finance/202507/orders/unsettled untuk mengambil
// daftar estimasi potongan & settlement bagi order yang belum settled.
func (c *Client) GetUnsettledTransactionsRaw(accessToken, shopCipher, pageToken string, pageSize int) ([]byte, int, error) {
	path := "/finance/202507/orders/unsettled"
	if pageSize <= 0 {
		pageSize = 20
	}

	q := url.Values{}
	q.Set("app_key", c.AppKey)
	q.Set("timestamp", strconv.FormatInt(time.Now().Unix(), 10))
	q.Set("shop_cipher", shopCipher)
	q.Set("page_size", strconv.Itoa(pageSize))
	q.Set("sort_field", "order_create_time")
	q.Set("sort_order", "DESC")
	if pageToken != "" {
		q.Set("page_token", pageToken)
	}
	q.Set("sign", GenerateSign(path, q, nil, c.AppSecret))

	req, err := http.NewRequest(http.MethodGet, c.OpenAPIBaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal membuat request unsettled TikTok: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-tts-access-token", accessToken)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("gagal request unsettled TikTok: %w", sanitizeErr(err))
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("gagal membaca response unsettled TikTok: %w", err)
	}
	return raw, resp.StatusCode, nil
}

type finance202507UnsettledEnvelope struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		NextPageToken string `json:"next_page_token"`
		TotalCount    int    `json:"total_count"`
		Transactions  []struct {
			ID                  string `json:"id"`
			OrderID             string `json:"order_id"`
			Type                string `json:"type"`
			Status              string `json:"status"`
			EstRevenueAmount    string `json:"est_revenue_amount"`
			EstFeeTaxAmount     string `json:"est_fee_tax_amount"`
			EstShippingCostAmt  string `json:"est_shipping_cost_amount"`
			EstSettlementAmount string `json:"est_settlement_amount"`
			FeeTaxBreakdown     struct {
				Fee struct {
					PlatformCommissionAmount string `json:"platform_commission_amount"`
					DynamicCommissionAmount  string `json:"dynamic_commission_amount"`
					VnFixInfrastructureFee   string `json:"vn_fix_infrastructure_fee"`
					TransactionFeeAmount     string `json:"transaction_fee_amount"`
				} `json:"fee"`
				Tax struct {
					Article22IncomeTaxWithheld string `json:"article_22_income_tax_withheld"`
				} `json:"tax"`
			} `json:"fee_tax_breakdown"`
			ShippingCostBreakdown struct {
				LogisticsServiceFee string `json:"logistics_service_fee"`
			} `json:"shipping_cost_breakdown"`
			RevenueBreakdown struct {
				SellerDiscountAmount string `json:"seller_discount_amount"`
			} `json:"revenue_breakdown"`
		} `json:"transactions"`
	} `json:"data"`
}

func ParseUnsettledTransactionsResponse(raw []byte) (map[string]*OrderSettlement, string, error) {
	var env finance202507UnsettledEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", fmt.Errorf("gagal parse JSON unsettled TikTok: %w", err)
	}
	if env.Code != 0 {
		return nil, "", fmt.Errorf("error unsettled TikTok [%d]: %s (request_id: %s)", env.Code, env.Message, env.RequestID)
	}

	out := make(map[string]*OrderSettlement, len(env.Data.Transactions))
	for _, tx := range env.Data.Transactions {
		if tx.OrderID == "" || (tx.Type != "" && tx.Type != "ORDER") {
			continue
		}
		res := &OrderSettlement{
			RevenueAmount:      ParseAmount(tx.EstRevenueAmount),
			SettlementAmount:   ParseAmount(tx.EstSettlementAmount),
			TotalChannelFee:    math.Abs(ParseAmount(tx.EstFeeTaxAmount)) + math.Abs(ParseAmount(tx.EstShippingCostAmt)),
			CommissionFee:      math.Abs(ParseAmount(tx.FeeTaxBreakdown.Fee.PlatformCommissionAmount)),
			ServiceFee:         math.Abs(ParseAmount(tx.FeeTaxBreakdown.Fee.DynamicCommissionAmount)),
			OrderProcessingFee: math.Abs(ParseAmount(tx.FeeTaxBreakdown.Fee.VnFixInfrastructureFee)),
			TransactionFee:     math.Abs(ParseAmount(tx.FeeTaxBreakdown.Fee.TransactionFeeAmount)),
			TaxAmount:          math.Abs(ParseAmount(tx.FeeTaxBreakdown.Tax.Article22IncomeTaxWithheld)),
			ShippingServiceFee: math.Abs(ParseAmount(tx.ShippingCostBreakdown.LogisticsServiceFee)),
			SellerDiscount:     math.Abs(ParseAmount(tx.RevenueBreakdown.SellerDiscountAmount)),
			IsSettled:          false,
		}
		knownSum := res.CommissionFee + res.ServiceFee + res.ShippingServiceFee +
			res.OrderProcessingFee + res.TransactionFee + res.TaxAmount
		if diff := res.TotalChannelFee - knownSum; diff > 0.5 {
			res.ServiceFee += math.Round(diff*100) / 100
		}

		// Jika terdapat beberapa baris per order_id, gabungkan nilainya
		if prev, exists := out[tx.OrderID]; exists {
			prev.RevenueAmount += res.RevenueAmount
			prev.SettlementAmount += res.SettlementAmount
			prev.TotalChannelFee += res.TotalChannelFee
			prev.CommissionFee += res.CommissionFee
			prev.ServiceFee += res.ServiceFee
			prev.ShippingServiceFee += res.ShippingServiceFee
			prev.OrderProcessingFee += res.OrderProcessingFee
			prev.TransactionFee += res.TransactionFee
			prev.TaxAmount += res.TaxAmount
			prev.SellerDiscount += res.SellerDiscount
		} else {
			out[tx.OrderID] = res
		}
	}
	return out, env.Data.NextPageToken, nil
}

// GetUnsettledTransactions menarik seluruh transaksi order TikTok yang belum settled (202507)
// beserta estimasi potongan dan estimasi dana cairnya dalam map[order_id]*OrderSettlement.
func (c *Client) GetUnsettledTransactions(accessToken, shopCipher string) (map[string]*OrderSettlement, error) {
	all := make(map[string]*OrderSettlement)
	pageToken := ""
	for page := 0; page < 20; page++ {
		raw, _, err := c.GetUnsettledTransactionsRaw(accessToken, shopCipher, pageToken, 100)
		if err != nil {
			return nil, err
		}
		batch, nextToken, err := ParseUnsettledTransactionsResponse(raw)
		if err != nil {
			return nil, err
		}
		for orderID, st := range batch {
			if prev, exists := all[orderID]; exists {
				prev.RevenueAmount += st.RevenueAmount
				prev.SettlementAmount += st.SettlementAmount
				prev.TotalChannelFee += st.TotalChannelFee
				prev.CommissionFee += st.CommissionFee
				prev.ServiceFee += st.ServiceFee
				prev.ShippingServiceFee += st.ShippingServiceFee
				prev.OrderProcessingFee += st.OrderProcessingFee
				prev.TransactionFee += st.TransactionFee
				prev.TaxAmount += st.TaxAmount
				prev.SellerDiscount += st.SellerDiscount
			} else {
				all[orderID] = st
			}
		}
		if nextToken == "" {
			break
		}
		pageToken = nextToken
	}
	return all, nil
}
