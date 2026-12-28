-- KEYS: meta, buyers, reservations, cancelled, outbox
-- ARGV: order_id, user_id, sale_id, event_id, expires_at
-- Balasan: {1, event} ok | {-1} habis | {-2} sudah beli | {-3} tidak aktif | {-4} sudah dibatalkan
local prev = redis.call('HGET', KEYS[3], ARGV[1])
if prev then
  if cjson.decode(prev).user_id == ARGV[2] then return {1, prev} end
  return {-2}
end
if redis.call('SISMEMBER', KEYS[4], ARGV[1]) == 1 then return {-4} end

local m = redis.call('HMGET', KEYS[1], 'stock', 'price', 'product_id', 'starts_at', 'ends_at')
if not m[1] then return {-3} end
local now = tonumber(redis.call('TIME')[1])
if now < tonumber(m[4]) or now >= tonumber(m[5]) then return {-3} end
if redis.call('HEXISTS', KEYS[2], ARGV[2]) == 1 then return {-2} end
if tonumber(m[1]) <= 0 then return {-1} end

local event = cjson.encode({
  event_id = ARGV[4], type = 'OrderCreated', order_id = ARGV[1], user_id = ARGV[2],
  flash_sale_id = ARGV[3], product_id = m[3], quantity = 1,
  unit_price = tonumber(m[2]), expires_at = ARGV[5],
})
-- XADD ditaruh pertama: bila gagal (mis. memori penuh), stok belum tersentuh.
redis.call('XADD', KEYS[5], '*', 'key', ARGV[1], 'payload', event)
redis.call('HINCRBY', KEYS[1], 'stock', -1)
redis.call('HSET', KEYS[2], ARGV[2], ARGV[1])
redis.call('HSET', KEYS[3], ARGV[1], event)
return {1, event}
