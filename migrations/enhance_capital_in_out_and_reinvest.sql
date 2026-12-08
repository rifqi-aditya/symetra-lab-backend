-- Migration: enhance_capital_in_out_and_reinvest.sql
-- Menambahkan tracking founder, sumber pos kas (untuk REINVEST), dan rekening terkait pada capital_records

ALTER TABLE public.capital_records
    ADD COLUMN IF NOT EXISTS founder VARCHAR(50) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS source_cash_account_code VARCHAR(50) NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS wallet_id UUID REFERENCES public.finance_wallets(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_capital_records_wallet_id ON public.capital_records(wallet_id);

-- Backfill metadata founder & tipe REINVEST untuk data historis secara aman (tanpa mengubah saldo kas/dompet)
UPDATE public.capital_records
SET founder = 'RIFQI'
WHERE founder = ''
  AND (description ILIKE '%Rifqi%' OR COALESCE(notes, '') ILIKE '%- R%');

UPDATE public.capital_records
SET founder = 'AURA'
WHERE founder = ''
  AND (description ILIKE '%Aura%' OR COALESCE(notes, '') ILIKE '%- A%');

UPDATE public.capital_records
SET type = 'REINVEST',
    founder = 'TOKO',
    source_cash_account_code = 'NET_PROFIT',
    updated_at = now()
WHERE description ILIKE '%Reinvest%';

UPDATE public.capital_records
SET founder = 'BERSAMA'
WHERE founder = '';
