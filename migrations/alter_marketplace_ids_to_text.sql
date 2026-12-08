-- Migration: alter_marketplace_ids_to_text.sql
-- Ubah 4 kolom ID marketplace dari BIGINT ke TEXT agar aman menampung ID lintas platform (Shopee + Tokopedia/TikTok)

ALTER TABLE public.order_marketplace_details
    ALTER COLUMN shop_id TYPE TEXT USING shop_id::text,
    ALTER COLUMN buyer_user_id TYPE TEXT USING buyer_user_id::text;

ALTER TABLE public.order_items
    ALTER COLUMN channel_item_id TYPE TEXT USING channel_item_id::text,
    ALTER COLUMN channel_model_id TYPE TEXT USING channel_model_id::text;
