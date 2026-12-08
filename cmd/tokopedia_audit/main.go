package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"symetra-lab-backend-v2/config"
	postgresRepo "symetra-lab-backend-v2/internal/repository/postgres"
	credUC "symetra-lab-backend-v2/internal/usecase/marketplacecred"
	tiktokUC "symetra-lab-backend-v2/internal/usecase/tiktok"
	pkgTikTok "symetra-lab-backend-v2/pkg/tiktok"
)

type dbProduct struct {
	SKU         string `gorm:"column:sku"`
	ParentName  string `gorm:"column:parent_name"`
	VariantName string `gorm:"column:variant_name"`
}

type itemSummary struct {
	SellerSKU   string
	ProductName string
	SkuName     string
	ProductID   string
	SkuID       string
	TotalQty    int
	OrderCount  int
	MinPrice    float64
	MaxPrice    float64
	Matched     bool
	MatchedName string
}

func main() {
	days := flag.Int("days", 90, "Jumlah hari ke belakang untuk menarik pesanan Tokopedia")
	outPath := flag.String("out", filepath.Join("..", "docs", "tokopedia_orders_audit.md"), "Path file Markdown output")
	checkFinance := flag.String("check-finance", "", "Jika diisi order_id, hanya tes GET statement_transactions (read-only)")
	checkUnsettled := flag.Bool("check-unsettled", false, "Tes GET /finance/202507/orders/unsettled (read-only)")
	flag.Parse()

	cfg := config.Load()
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  cfg.DatabaseURL,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Error),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "DB error: %v\n", err)
		os.Exit(1)
	}

	ctx := context.Background()
	credRepo := postgresRepo.NewMarketplaceCredentialRepository(db, cfg.EncryptionKey)
	cUC := credUC.NewUseCase(credRepo, cfg)
	tRepo := postgresRepo.NewTikTokRepository(db)
	tUC := tiktokUC.NewTikTokUseCases(tRepo, cUC)

	shop, err := tUC.GetValidShop(ctx, "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "GetValidShop error: %v\n", err)
		os.Exit(1)
	}
	client, err := cUC.GetTikTokClient(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "GetTikTokClient error: %v\n", err)
		os.Exit(1)
	}

	if *checkFinance != "" {
		raw, status, err := client.GetOrderStatementTransactionsRaw(shop.AccessToken(), shop.ShopCipher(), *checkFinance)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Finance API error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("HTTP %d\n%s\n", status, string(raw))
		return
	}

	if *checkUnsettled {
		raw, status, err := client.GetUnsettledTransactionsRaw(shop.AccessToken(), shop.ShopCipher(), "", 5)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Unsettled API error: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("HTTP %d\n%s\n", status, string(raw))
		return
	}

	now := time.Now()
	from := now.AddDate(0, 0, -*days)

	fmt.Printf("Menarik pesanan Tokopedia (%s / ID %s) untuk %d hari terakhir (READ-ONLY)...\n", shop.ShopName(), shop.ShopID(), *days)
	orders, err := client.SearchOrders(shop.AccessToken(), shop.ShopCipher(), from, now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "SearchOrders error: %v\n", err)
		os.Exit(1)
	}

	// Muat seluruh produk aktif dari DB (READ-ONLY)
	var dbProds []dbProduct
	if err := db.Raw(`
		SELECT COALESCE(p.sku, '') AS sku, COALESCE(pp.name, '') AS parent_name, COALESCE(p.variant_name, '') AS variant_name
		FROM public.products p
		LEFT JOIN public.parent_products pp ON pp.id = p.parent_id
		WHERE p.sku IS NOT NULL AND TRIM(p.sku) != ''
	`).Scan(&dbProds).Error; err != nil {
		fmt.Fprintf(os.Stderr, "Query products error: %v\n", err)
		os.Exit(1)
	}

	skuMap := make(map[string]string, len(dbProds))
	for _, p := range dbProds {
		k := strings.ToLower(strings.TrimSpace(p.SKU))
		label := p.ParentName
		if p.VariantName != "" && p.VariantName != "Standard" {
			label = label + " (" + p.VariantName + ")"
		}
		skuMap[k] = label
	}

	statusCount := make(map[string]int)
	summaryMap := make(map[string]*itemSummary)

	type orderRow struct {
		ID       string
		Date     string
		Status   string
		Buyer    string
		Total    float64
		ItemsStr string
	}
	var orderRows []orderRow

	for _, o := range orders {
		statusCount[o.Status]++

		// Agregasi item per order
		orderItemQty := make(map[string]int)
		orderItemMeta := make(map[string]pkgTikTok.OrderLineItem)
		var itemKeys []string
		for _, li := range o.LineItems {
			key := li.ProductID + "|" + li.SkuID + "|" + strings.TrimSpace(li.SellerSKU)
			if _, ok := orderItemQty[key]; !ok {
				itemKeys = append(itemKeys, key)
				orderItemMeta[key] = li
			}
			orderItemQty[key]++
		}

		var itemDesc []string
		for _, key := range itemKeys {
			li := orderItemMeta[key]
			qty := orderItemQty[key]
			sku := strings.TrimSpace(li.SellerSKU)
			price := pkgTikTok.ParseAmount(li.SalePrice)
			if price <= 0 {
				price = pkgTikTok.ParseAmount(li.OriginalPrice)
			}

			matchedName, isMatched := "", false
			if sku != "" {
				if name, ok := skuMap[strings.ToLower(sku)]; ok {
					isMatched = true
					matchedName = name
				}
			}

			s, ok := summaryMap[key]
			if !ok {
				s = &itemSummary{
					SellerSKU:   sku,
					ProductName: li.ProductName,
					SkuName:     li.SkuName,
					ProductID:   li.ProductID,
					SkuID:       li.SkuID,
					MinPrice:    price,
					MaxPrice:    price,
					Matched:     isMatched,
					MatchedName: matchedName,
				}
				summaryMap[key] = s
			}
			s.TotalQty += qty
			s.OrderCount++
			if price > 0 && (s.MinPrice == 0 || price < s.MinPrice) {
				s.MinPrice = price
			}
			if price > s.MaxPrice {
				s.MaxPrice = price
			}

			tag := "❌ UNMAPPED"
			if isMatched {
				tag = "✅"
			}
			skuDisplay := sku
			if skuDisplay == "" {
				skuDisplay = "(kosong)"
			}
			itemDesc = append(itemDesc, fmt.Sprintf("%s %dx %s [SKU: `%s`]", tag, qty, sanitizeMD(li.ProductName), sanitizeMD(skuDisplay)))
		}

		buyer := "-"
		if o.RecipientAddress != nil && o.RecipientAddress.Name != "" {
			buyer = o.RecipientAddress.Name
		}
		dt := "-"
		if o.CreateTime > 0 {
			dt = time.Unix(o.CreateTime, 0).Format("2006-01-02 15:04")
		}
		total := pkgTikTok.ParseAmount(o.Payment.SubTotal)
		if total <= 0 {
			total = pkgTikTok.ParseAmount(o.Payment.TotalAmount)
		}

		orderRows = append(orderRows, orderRow{
			ID:       o.ID,
			Date:     dt,
			Status:   o.Status,
			Buyer:    buyer,
			Total:    total,
			ItemsStr: strings.Join(itemDesc, "<br>"),
		})
	}

	var unmapped, matched []*itemSummary
	for _, s := range summaryMap {
		if s.Matched {
			matched = append(matched, s)
		} else {
			unmapped = append(unmapped, s)
		}
	}
	sort.Slice(unmapped, func(i, j int) bool { return unmapped[i].TotalQty > unmapped[j].TotalQty })
	sort.Slice(matched, func(i, j int) bool { return matched[i].TotalQty > matched[j].TotalQty })

	var sb strings.Builder
	sb.WriteString("# Audit Pesanan & SKU Tokopedia / TikTok Shop (Read-Only)\n\n")
	sb.WriteString(fmt.Sprintf("- **Waktu tarik:** %s\n", now.Format("2006-01-02 15:04:05 MST")))
	sb.WriteString(fmt.Sprintf("- **Toko:** %s (`%s`)\n", shop.ShopName(), shop.ShopID()))
	sb.WriteString(fmt.Sprintf("- **Rentang waktu:** %s s/d %s (%d hari)\n", from.Format("2006-01-02"), now.Format("2006-01-02"), *days))
	sb.WriteString(fmt.Sprintf("- **Total pesanan ditarik:** %d\n", len(orders)))
	sb.WriteString(fmt.Sprintf("- **Produk/SKU unik BELUM terdaftar (`UNMAPPED`):** %d\n", len(unmapped)))
	sb.WriteString(fmt.Sprintf("- **Produk/SKU unik SUDAH cocok (`MATCHED`):** %d\n\n", len(matched)))

	sb.WriteString("## Ringkasan Status Pesanan\n\n")
	sb.WriteString("| Status TikTok | Jumlah |\n|---|---:|\n")
	statuses := make([]string, 0, len(statusCount))
	for st := range statusCount {
		statuses = append(statuses, st)
	}
	sort.Strings(statuses)
	for _, st := range statuses {
		sb.WriteString(fmt.Sprintf("| `%s` | %d |\n", st, statusCount[st]))
	}
	sb.WriteString("\n")

	sb.WriteString("## 1. Produk / SKU BELUM Terdaftar di DB (`UNMAPPED`)\n\n")
	if len(unmapped) == 0 {
		sb.WriteString("_Semua item sudah cocok dengan katalog `products`._\n\n")
	} else {
		sb.WriteString("| # | Seller SKU | Nama Produk | Varian | Qty Terjual | Jml Order | Harga Jual | Product ID / SKU ID |\n")
		sb.WriteString("|---:|---|---|---|---:|---:|---:|---|\n")
		for i, u := range unmapped {
			sku := u.SellerSKU
			if sku == "" {
				sku = "_(kosong)_"
			} else {
				sku = "`" + sanitizeMD(sku) + "`"
			}
			priceStr := fmt.Sprintf("Rp %.0f", u.MaxPrice)
			if u.MinPrice != u.MaxPrice {
				priceStr = fmt.Sprintf("Rp %.0f – %.0f", u.MinPrice, u.MaxPrice)
			}
			sb.WriteString(fmt.Sprintf("| %d | %s | %s | %s | %d | %d | %s | `%s` / `%s` |\n",
				i+1, sku, sanitizeMD(u.ProductName), sanitizeMD(u.SkuName), u.TotalQty, u.OrderCount, priceStr, u.ProductID, u.SkuID))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 2. Produk / SKU SUDAH Cocok di DB (`MATCHED`)\n\n")
	if len(matched) == 0 {
		sb.WriteString("_Belum ada item yang cocok._\n\n")
	} else {
		sb.WriteString("| # | Seller SKU | Nama Produk Tokopedia | Cocok ke Produk DB | Qty Terjual | Jml Order |\n")
		sb.WriteString("|---:|---|---|---|---:|---:|\n")
		for i, m := range matched {
			sb.WriteString(fmt.Sprintf("| %d | `%s` | %s | %s | %d | %d |\n",
				i+1, sanitizeMD(m.SellerSKU), sanitizeMD(m.ProductName), sanitizeMD(m.MatchedName), m.TotalQty, m.OrderCount))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## 3. Daftar Lengkap Pesanan\n\n")
	sb.WriteString("| # | Order ID | Tanggal | Status | Pembeli | Subtotal | Item |\n")
	sb.WriteString("|---:|---|---|---|---|---:|---|\n")
	for i, r := range orderRows {
		sb.WriteString(fmt.Sprintf("| %d | `%s` | %s | `%s` | %s | Rp %.0f | %s |\n",
			i+1, r.ID, r.Date, r.Status, sanitizeMD(r.Buyer), r.Total, r.ItemsStr))
	}

	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "Mkdir error: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outPath, []byte(sb.String()), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "WriteFile error: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Selesai! %d pesanan (%d UNMAPPED, %d MATCHED) disimpan ke %s\n", len(orders), len(unmapped), len(matched), *outPath)
}

func sanitizeMD(s string) string {
	s = strings.ReplaceAll(s, "|", "\\|")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", "")
	return strings.TrimSpace(s)
}
