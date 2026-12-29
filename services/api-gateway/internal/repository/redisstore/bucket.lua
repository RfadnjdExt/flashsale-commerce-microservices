-- KEYS: bucket...; ARGV: rate, burst per bucket
-- Balasan: 0 bila diizinkan, selain itu milidetik sampai boleh mencoba lagi.
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
local tokens, wait = {}, 0
for i, key in ipairs(KEYS) do
  local rate, burst = tonumber(ARGV[2*i-1]), tonumber(ARGV[2*i])
  local s = redis.call('HMGET', key, 'tokens', 'ts')
  local n = tonumber(s[1]) or burst
  n = math.min(burst, n + (now - (tonumber(s[2]) or now)) * rate / 1000)
  tokens[i] = n
  if n < 1 then wait = math.max(wait, math.ceil((1 - n) * 1000 / rate)) end
end
for i, key in ipairs(KEYS) do
  local rate, burst = tonumber(ARGV[2*i-1]), tonumber(ARGV[2*i])
  local n = tokens[i]
  if wait == 0 then n = n - 1 end
  redis.call('HSET', key, 'tokens', n, 'ts', now)
  redis.call('PEXPIRE', key, math.ceil(burst * 1000 / rate) + 1000)
end
return wait
