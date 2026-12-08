package tiktok

import "testing"

func TestParseUnsettledTransactionsResponse(t *testing.T) {
	raw := []byte(`{
		"code": 0,
		"message": "Success",
		"request_id": "req-1",
		"data": {
			"next_page_token": "",
			"total_count": 1,
			"transactions": [
				{
					"id": "7716553111388587782",
					"order_id": "587641308231271905",
					"type": "ORDER",
					"status": "UNSETTLED",
					"est_revenue_amount": "125210",
					"est_fee_tax_amount": "-23788",
					"est_shipping_cost_amount": "0",
					"est_settlement_amount": "101422",
					"fee_tax_breakdown": {
						"fee": {
							"platform_commission_amount": "-10000",
							"dynamic_commission_amount": "-10017",
							"vn_fix_infrastructure_fee": "-1250",
							"transaction_fee_amount": "0"
						},
						"tax": {
							"article_22_income_tax_withheld": "-500"
						}
					},
					"shipping_cost_breakdown": {
						"logistics_service_fee": "0"
					},
					"revenue_breakdown": {
						"seller_discount_amount": "0"
					}
				}
			]
		}
	}`)

	parsed, nextToken, err := ParseUnsettledTransactionsResponse(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if nextToken != "" {
		t.Fatalf("expected empty nextToken, got %q", nextToken)
	}
	st, ok := parsed["587641308231271905"]
	if !ok {
		t.Fatalf("expected order 587641308231271905 in map")
	}
	if st.IsSettled {
		t.Fatalf("expected IsSettled=false")
	}
	if st.RevenueAmount != 125210 || st.SettlementAmount != 101422 || st.TotalChannelFee != 23788 {
		t.Fatalf("unexpected amounts: %+v", st)
	}
	if st.CommissionFee != 10000 || st.OrderProcessingFee != 1250 || st.TaxAmount != 500 {
		t.Fatalf("unexpected breakdown: %+v", st)
	}
}
