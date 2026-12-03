-- ==============================================================================
-- MIGRATION: DROP COMPONENT DEFAULT MARKUP
-- - Drops default_markup_percent from components (components are now priced at
--   base cost and included in marginable HPP directly).
-- ==============================================================================

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = 'public' AND table_name = 'components' AND column_name = 'default_markup_percent'
    ) THEN
        ALTER TABLE public.components DROP COLUMN default_markup_percent;
    END IF;
END $$;
