INSERT INTO products (id, sku, name, price, stock)
VALUES ('11111111-1111-1111-1111-111111111111','FS-001','Ponsel Flash Sale',3000000,100)
ON CONFLICT DO NOTHING;
INSERT INTO flash_sales (id, product_id, sale_price, total_stock, starts_at, ends_at)
VALUES ('22222222-2222-2222-2222-222222222222','11111111-1111-1111-1111-111111111111',999000,100,now(),now()+interval '1 day')
ON CONFLICT (id) DO UPDATE SET starts_at = EXCLUDED.starts_at, ends_at = EXCLUDED.ends_at;
