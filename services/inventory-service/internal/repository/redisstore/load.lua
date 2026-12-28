-- Stok hanya diisi sekali; jadwal dan harga boleh diperbarui.
local loaded = redis.call('HSETNX', KEYS[1], 'stock', ARGV[1])
redis.call('HSET', KEYS[1], 'price', ARGV[2], 'product_id', ARGV[3], 'starts_at', ARGV[4], 'ends_at', ARGV[5])
return loaded
