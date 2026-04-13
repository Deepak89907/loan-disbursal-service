package middleware

import (
	"loan-disbursal-service/config"
	"loan-disbursal-service/utils"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type rateLimiter struct {
	mu       sync.Mutex
	tokens   float64
	maxRate  float64
	lastTime time.Time
}

func newRateLimiter(rps int) *rateLimiter {
	return &rateLimiter{
		tokens:   float64(rps),
		maxRate:  float64(rps),
		lastTime: time.Now(),
	}
}

func (rl *rateLimiter) allow() bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(rl.lastTime).Seconds()
	rl.lastTime = now

	rl.tokens += elapsed * rl.maxRate
	if rl.tokens > rl.maxRate {
		rl.tokens = rl.maxRate
	}

	if rl.tokens < 1 {
		return false
	}

	rl.tokens--
	return true
}

func RateLimiterMiddleware() gin.HandlerFunc {
	limiter := newRateLimiter(config.Env.RateLimitRPS)

	return func(c *gin.Context) {
		if !limiter.allow() {
			utils.TooManyRequests(c, "rate limit exceeded, please try again later")
			c.Abort()
			return
		}
		c.Next()
	}
}
