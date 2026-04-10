// Package redis provides a distributed rate limiter for expox backed by Redis.
package redis

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const DefaultKey = "expox:ratelimit:global"

var tokenBucketScript = goredis.NewScript(`
local key = KEYS[1]
local requested = tonumber(ARGV[1])
local max_tokens = tonumber(ARGV[2])
local refill_rate = tonumber(ARGV[3])
local now = tonumber(ARGV[4])

local data = redis.call('HMGET', key, 'tokens', 'last_refill')
local tokens = tonumber(data[1])
local last_refill = tonumber(data[2])

if tokens == nil then
    tokens = max_tokens
    last_refill = now
end

local elapsed = (now - last_refill) / 1000000.0
if elapsed > 0 then
    local refilled = elapsed * refill_rate
    tokens = math.min(max_tokens, tokens + refilled)
    last_refill = now
end

tokens = tokens - requested
redis.call('HMSET', key, 'tokens', tokens, 'last_refill', last_refill)
redis.call('EXPIRE', key, 60)

if tokens >= 0 then
    return 0
end

local wait_ms = math.ceil((-tokens) / refill_rate * 1000)
return wait_ms
`)

// Limiter is a distributed token bucket rate limiter backed by Redis.
// It implements limiter.Limiter.
type Limiter struct {
	rdb   goredis.UniversalClient
	key   string
	rate  int
	burst int
}

// New creates a distributed rate limiter.
// key defaults to DefaultKey if empty.
func New(rdb goredis.UniversalClient, key string, rateLimit, burst int) *Limiter {
	if key == "" {
		key = DefaultKey
	}
	return &Limiter{rdb: rdb, key: key, rate: rateLimit, burst: burst}
}

func (l *Limiter) Wait(ctx context.Context, n int) error {
	if n <= 0 {
		return nil
	}
	remaining := n
	for remaining > 0 {
		take := min(remaining, l.burst)
		waitMs, err := l.tryAcquire(ctx, take)
		if err != nil {
			return err
		}
		if waitMs > 0 {
			timer := time.NewTimer(time.Duration(waitMs) * time.Millisecond)
			select {
			case <-timer.C:
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return ctx.Err()
			}
		}
		remaining -= take
	}
	return nil
}

func (l *Limiter) tryAcquire(ctx context.Context, tokens int) (int64, error) {
	now := time.Now().UnixMicro()
	result, err := tokenBucketScript.Run(ctx, l.rdb,
		[]string{l.key}, tokens, l.burst, l.rate, now,
	).Int64()
	if err != nil {
		return 0, err
	}
	return result, nil
}
