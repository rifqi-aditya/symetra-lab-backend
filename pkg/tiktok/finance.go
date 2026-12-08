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
	if len(env.Data.SkuTransactions) == 0 && env.Data.SettlementAmount == "" {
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
