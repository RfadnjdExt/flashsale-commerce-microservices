-- KEYS: meta, buyers, reservations, cancelled; ARGV: order_id
-- Tandai batal agar order_id yang sama tidak bisa memotong stok lagi.
redis.call('SADD', KEYS[4], ARGV[1])
local prev = redis.call('HGET', KEYS[3], ARGV[1])
if not prev then return 0 end
local user = cjson.decode(prev).user_id
redis.call('HDEL', KEYS[3], ARGV[1])
if redis.call('HGET', KEYS[2], user) == ARGV[1] then redis.call('HDEL', KEYS[2], user) end
redis.call('HINCRBY', KEYS[1], 'stock', 1)
return 1
