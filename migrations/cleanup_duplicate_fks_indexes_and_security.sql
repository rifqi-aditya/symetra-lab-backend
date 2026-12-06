-- Migration: cleanup_duplicate_fks_indexes_and_security.sql
-- Technical debt cleanup:
-- 1. Revoke EXECUTE on SECURITY DEFINER event trigger function public.rls_auto_enable()
-- 2. Drop duplicate FKs and duplicate index
-- 3. Drop unused single-tenant idx_*_user_id indexes
-- 4. Add missing FK covering indexes

REVOKE EXECUTE ON FUNCTION public.rls_auto_enable() FROM PUBLIC, anon, authenticated;

ALTER TABLE public.filaments DROP CONSTRAINT IF EXISTS fk_filaments_profile;
ALTER TABLE public.machine_maintenance_parts DROP CONSTRAINT IF EXISTS fk_machines_maintenance_parts;

DROP INDEX IF EXISTS public.idx_order_marketplace_details_order_sn;

DROP INDEX IF EXISTS public.idx_components_user_id;
DROP INDEX IF EXISTS public.idx_filament_material_rates_user_id;
DROP INDEX IF EXISTS public.idx_filament_profiles_user_id;
DROP INDEX IF EXISTS public.idx_filaments_user_id;
DROP INDEX IF EXISTS public.idx_machines_user_id;
DROP INDEX IF EXISTS public.idx_packaging_items_user_id;
DROP INDEX IF EXISTS public.idx_parent_products_user_id;
DROP INDEX IF EXISTS public.idx_product_categories_user_id;

CREATE INDEX IF NOT EXISTS idx_order_allocations_cash_account_id ON public.order_allocations(cash_account_id);
CREATE INDEX IF NOT EXISTS idx_capital_records_linked_transaction_id ON public.capital_records(linked_transaction_id);
CREATE INDEX IF NOT EXISTS idx_purchase_orders_linked_transaction_id ON public.purchase_orders(linked_transaction_id);
