-- Migration: create_finance_wallets_and_sync_tokopedia_income.sql
-- Fase A ERP Finance:
-- 1. Tabel finance_wallets (SeaBank, Dompet Shopee, Dompet Tokopedia)
-- 2. Kolom wallet_id, to_wallet_id, is_reimbursed, reimbursed_at pada finance_transactions
-- 3. Klasifikasi ulang 2 transaksi CAPEX & Profit Sharing dari OTHER_EXPENSE
-- 4. Backfill 57 transaksi pencairan SALES_TOKOPEDIA (TOKOPEDIA_ESCROW)

CREATE TABLE IF NOT EXISTS public.finance_wallets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) NOT NULL UNIQUE,
    name VARCHAR(100) NOT NULL,
    type VARCHAR(30) NOT NULL,
    opening_balance NUMERIC NOT NULL DEFAULT 0,
    opening_date DATE NOT NULL DEFAULT CURRENT_DATE,
    current_balance NUMERIC NOT NULL DEFAULT 0,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO public.finance_wallets (code, name, type) VALUES
    ('SEABANK', 'SeaBank Toko', 'BANK'),
    ('SHOPEE_WALLET', 'Dompet Shopee Seller', 'MARKETPLACE'),
    ('TOKOPEDIA_WALLET', 'Dompet Tokopedia / TikTok Shop', 'MARKETPLACE')
ON CONFLICT (code) DO NOTHING;

ALTER TABLE public.finance_transactions
    ADD COLUMN IF NOT EXISTS wallet_id UUID REFERENCES public.finance_wallets(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS to_wallet_id UUID REFERENCES public.finance_wallets(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS is_reimbursed BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS reimbursed_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_finance_transactions_wallet_id ON public.finance_transactions(wallet_id);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_to_wallet_id ON public.finance_transactions(to_wallet_id);

UPDATE public.finance_transactions
SET wallet_id = (SELECT id FROM public.finance_wallets WHERE code = 'SHOPEE_WALLET')
WHERE category = 'SALES_SHOPEE' AND wallet_id IS NULL;

UPDATE public.finance_transactions
SET wallet_id = (SELECT id FROM public.finance_wallets WHERE code = 'SEABANK')
WHERE category = 'SALES_MANUAL' AND wallet_id IS NULL;

UPDATE public.finance_transactions
SET category = 'CAPEX_EQUIPMENT', updated_at = now()
WHERE category = 'OTHER_EXPENSE' AND description ILIKE '%Reinvest Pembelian Mesin%';

UPDATE public.finance_transactions
SET category = 'PROFIT_SHARING', updated_at = now()
WHERE category = 'OTHER_EXPENSE' AND description ILIKE '%Profit Sharing%';

INSERT INTO public.finance_transactions (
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
    (SELECT id FROM public.finance_wallets WHERE code = 'TOKOPEDIA_WALLET'),
    true,
    now(),
    now()
FROM public.orders o
WHERE o.channel = 'TOKOPEDIA'
  AND o.payment_status = 'PAID'
  AND o.status != 'CANCELLED'
  AND o.net_amount > 0
ON CONFLICT (reference_type, reference_id)
WHERE reference_type IS NOT NULL AND reference_type != ''
  AND reference_id IS NOT NULL AND reference_id != ''
DO UPDATE SET
    amount = EXCLUDED.amount,
    wallet_id = EXCLUDED.wallet_id,
    updated_at = now();
