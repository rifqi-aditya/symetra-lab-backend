package postgres

import (
	"context"

	"gorm.io/gorm"
)

// SyncManualOrdersFinanceTransactions synchronizes paid manual/offline orders with finance_transactions.
// Paid orders create/update an INCOME record; unpaid/cancelled orders have their records removed.
func SyncManualOrdersFinanceTransactions(ctx context.Context, db *gorm.DB) error {
	manualSyncSQL := `
		-- 1. Upsert transaksi pemasukan untuk pesanan manual/offline yang berstatus PAID dan tidak CANCELLED
		INSERT INTO finance_transactions (
			id,
			type,
			category,
			amount,
			quantity,
			description,
			transaction_date,
			reference_type,
			reference_id,
			notes,
			wallet_id,
			is_reimbursed,
			created_at,
			updated_at
		)
		SELECT 
			gen_random_uuid(),
			'INCOME',
			'SALES_MANUAL',
			COALESCE(CASE WHEN o.gross_amount > 0 THEN o.gross_amount ELSE o.net_amount END, 0),
			1,
			'Penjualan Langsung - ' || o.order_number,
			o.created_at,
			'MANUAL_ORDER',
			o.id::text,
			'Pesanan langsung workshop lunas',
			(SELECT id FROM finance_wallets WHERE code = 'SEABANK'),
			true,
			NOW(),
			NOW()
		FROM orders o
		WHERE (o.channel = 'MANUAL' OR o.channel NOT IN ('SHOPEE', 'TOKOPEDIA'))
		  AND o.payment_status = 'PAID' 
		  AND o.status != 'CANCELLED'
		  AND (o.gross_amount > 0 OR o.net_amount > 0)
		ON CONFLICT (reference_type, reference_id) 
		WHERE reference_type IS NOT NULL AND reference_type != '' 
		  AND reference_id IS NOT NULL AND reference_id != ''
		DO UPDATE SET
			amount = EXCLUDED.amount,
			description = EXCLUDED.description,
			transaction_date = EXCLUDED.transaction_date,
			wallet_id = COALESCE(finance_transactions.wallet_id, EXCLUDED.wallet_id),
			updated_at = NOW();

		-- 2. Hapus transaksi pemasukan untuk pesanan manual yang status pembayarannya bukan PAID atau dibatalkan
		DELETE FROM finance_transactions
		WHERE reference_type = 'MANUAL_ORDER'
		  AND reference_id IN (
			  SELECT o.id::text 
			  FROM orders o 
			  WHERE (o.channel = 'MANUAL' OR o.channel NOT IN ('SHOPEE', 'TOKOPEDIA'))
			    AND (o.payment_status != 'PAID' OR o.status = 'CANCELLED')
		  );

		-- 3. Hapus transaksi pemasukan dari pesanan manual yang sudah dihapus dari tabel orders
		DELETE FROM finance_transactions
		WHERE reference_type = 'MANUAL_ORDER'
		  AND reference_id NOT IN (
			  SELECT o.id::text FROM orders o 
			  WHERE (o.channel = 'MANUAL' OR o.channel NOT IN ('SHOPEE', 'TOKOPEDIA'))
		  );
	`
	return db.WithContext(ctx).Exec(manualSyncSQL).Error
}

// SyncCashAccountLedger synchronizes running allocated_amount, spent_amount, and current_balance
// across all 8 cash accounts in the database from settled orders and recorded expenses.
// It also ensures manual order transactions and settled Shopee escrow payouts are automatically kept in sync in finance_transactions.
func SyncCashAccountLedger(ctx context.Context, db *gorm.DB) error {
	// 1. Pastikan transaksi pesanan manual selalu sinkron terlebih dahulu
	_ = SyncManualOrdersFinanceTransactions(ctx, db)

	// 2. Sinkronisasi transaksi escrow Shopee yang sudah RELEASED agar nilai nominalnya persis sama dengan escrow_amount akhir,
	//    serta hapus catatan prematur jika status pembayaran order belum PAID atau dibatalkan
	shopeeSyncSQL := `
		UPDATE finance_transactions ft
		SET amount = m.escrow_amount,
		    wallet_id = COALESCE(ft.wallet_id, (SELECT id FROM finance_wallets WHERE code = 'SHOPEE_WALLET')),
		    updated_at = NOW()
		FROM order_marketplace_details m
		JOIN orders o ON o.id = m.order_id
		WHERE ft.type = 'INCOME'
		  AND ft.reference_type = 'SHOPEE_ESCROW'
		  AND ft.reference_id = o.order_number
		  AND m.escrow_amount > 0
		  AND m.financial_status = 'RELEASED'
		  AND (ft.amount != m.escrow_amount OR ft.wallet_id IS NULL);

		DELETE FROM finance_transactions
		WHERE reference_type = 'SHOPEE_ESCROW'
		  AND reference_id IN (
			  SELECT o.order_number
			  FROM orders o
			  WHERE o.channel = 'SHOPEE'
			    AND (o.payment_status != 'PAID' OR o.status = 'CANCELLED')
		  );
	`
	_ = db.WithContext(ctx).Exec(shopeeSyncSQL).Error

	// 2b. Sinkronisasi otomatis transaksi settlement Tokopedia yang sudah PAID (SETTLED) ke finance_transactions
	tokopediaSyncSQL := `
		INSERT INTO finance_transactions (
			id, type, category, amount, quantity, description, transaction_date,
			reference_type, reference_id, notes, wallet_id, is_reimbursed, created_at, updated_at
		)
		SELECT
			gen_random_uuid(),
			'INCOME',
			'SALES_TOKOPEDIA',
			o.net_amount,
			1,
			'Settlement Tokopedia - Order ' || o.order_number,
			COALESCE(o.paid_at, o.updated_at, o.created_at),
			'TOKOPEDIA_ESCROW',
			o.order_number,
			'Dana settlement Tokopedia/TikTok Shop cair',
			(SELECT id FROM finance_wallets WHERE code = 'TOKOPEDIA_WALLET'),
			true,
			NOW(),
			NOW()
		FROM orders o
		WHERE o.channel = 'TOKOPEDIA'
		  AND o.payment_status = 'PAID'
		  AND o.status != 'CANCELLED'
		  AND o.net_amount > 0
		ON CONFLICT (reference_type, reference_id)
		WHERE reference_type IS NOT NULL AND reference_type != ''
		  AND reference_id IS NOT NULL AND reference_id != ''
		DO UPDATE SET
			amount = EXCLUDED.amount,
			wallet_id = COALESCE(finance_transactions.wallet_id, EXCLUDED.wallet_id),
			updated_at = NOW();

		DELETE FROM finance_transactions
		WHERE reference_type = 'TOKOPEDIA_ESCROW'
		  AND reference_id IN (
			  SELECT o.order_number
			  FROM orders o
			  WHERE o.channel = 'TOKOPEDIA'
			    AND (o.payment_status != 'PAID' OR o.status = 'CANCELLED')
		  );
	`
	_ = db.WithContext(ctx).Exec(tokopediaSyncSQL).Error

	// 2c. Sinkronisasi current_balance pada setiap finance_wallets dari opening_balance + mutasi
	walletSyncSQL := `
		UPDATE finance_wallets w
		SET current_balance = w.opening_balance
			+ COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE wallet_id = w.id AND type IN ('INCOME', 'CAPITAL_IN')), 0)
			+ COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE to_wallet_id = w.id AND type = 'TRANSFER'), 0)
			- COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE wallet_id = w.id AND type IN ('TRANSFER', 'CAPITAL_OUT')), 0)
			- COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE wallet_id = w.id AND type = 'EXPENSE' AND is_reimbursed = true), 0),
		    updated_at = NOW();
	`
	_ = db.WithContext(ctx).Exec(walletSyncSQL).Error

	// 3. Sinkronisasi buku besar 8 pos kas (menggunakan tabel relasional order_allocations)
	syncSQL := `
		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'FILAMENT' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'FILAMENT'), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'FILAMENT' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'FILAMENT'), 0),
			updated_at = NOW()
		WHERE code = 'FILAMENT';

		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'EMERGENCY' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'EMERGENCY_FUND'), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'EMERGENCY' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'EMERGENCY_FUND'), 0),
			updated_at = NOW()
		WHERE code = 'EMERGENCY';

		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'COMPONENT' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'HARDWARE'), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'COMPONENT' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'HARDWARE'), 0),
			updated_at = NOW()
		WHERE code = 'COMPONENT';

		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'PACKAGING' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'PACKAGING'), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'PACKAGING' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'PACKAGING'), 0),
			updated_at = NOW()
		WHERE code = 'PACKAGING';

		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'ELECTRICITY' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'ELECTRICITY'), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'ELECTRICITY' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'ELECTRICITY'), 0),
			updated_at = NOW()
		WHERE code = 'ELECTRICITY';

		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'MAINTENANCE' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'MACHINE_MAINTENANCE'), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'MAINTENANCE' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category = 'MACHINE_MAINTENANCE'), 0),
			updated_at = NOW()
		WHERE code = 'MAINTENANCE';

		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'DEPRECIATION' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND (category = 'MACHINE_PURCHASE' OR (category = 'CAPITAL_REINVEST' AND cash_account_id = (SELECT id FROM cash_accounts WHERE code = 'DEPRECIATION')))), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'DEPRECIATION' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND (category = 'MACHINE_PURCHASE' OR (category = 'CAPITAL_REINVEST' AND cash_account_id = (SELECT id FROM cash_accounts WHERE code = 'DEPRECIATION')))), 0),
			updated_at = NOW()
		WHERE code = 'DEPRECIATION';

		UPDATE cash_accounts SET 
			allocated_amount = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'NET_PROFIT' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0),
			spent_amount = COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category NOT IN ('FILAMENT','HARDWARE','PACKAGING','ELECTRICITY','MACHINE_MAINTENANCE','MACHINE_PURCHASE','EMERGENCY_FUND','REIMBURSEMENT') AND NOT (category = 'CAPITAL_REINVEST' AND cash_account_id IS NOT NULL AND cash_account_id = (SELECT id FROM cash_accounts WHERE code = 'DEPRECIATION'))), 0),
			current_balance = COALESCE((SELECT SUM(oa.amount) FROM order_allocations oa JOIN orders o ON o.id = oa.order_id WHERE oa.account_code = 'NET_PROFIT' AND o.payment_status = 'PAID' AND o.status != 'CANCELLED'), 0) - COALESCE((SELECT SUM(amount) FROM finance_transactions WHERE type = 'EXPENSE' AND category NOT IN ('FILAMENT','HARDWARE','PACKAGING','ELECTRICITY','MACHINE_MAINTENANCE','MACHINE_PURCHASE','EMERGENCY_FUND','REIMBURSEMENT') AND NOT (category = 'CAPITAL_REINVEST' AND cash_account_id IS NOT NULL AND cash_account_id = (SELECT id FROM cash_accounts WHERE code = 'DEPRECIATION'))), 0),
			updated_at = NOW()
		WHERE code = 'NET_PROFIT';
	`
	return db.WithContext(ctx).Exec(syncSQL).Error
}
