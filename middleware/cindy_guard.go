package middleware

import (
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

// Cindy desktop authorization hardening.
//
// The consent page must never be rendered inside another site's frame, or a
// hostile page could overlay it and trick a signed-in teacher into clicking
// "Authorize" (clickjacking). The headers are only added to the consent page
// and its API, so the rest of the dashboard keeps its current behaviour.

// CindyAuthorizePagePath is the frontend route of the consent page.
const CindyAuthorizePagePath = "/cindy/authorize"

const (
	// A classroom of about 40 computers usually shares one public IP and may
	// sign in at the same time; leave headroom for retries.
	defaultCindyTokenRateLimit         = 120
	defaultCindyTokenRateLimitDuration = 10 * 60
)

func setNoFrameHeaders(c *gin.Context) {
	c.Header("Content-Security-Policy", "frame-ancestors 'none'")
	c.Header("X-Frame-Options", "DENY")
}

// CindyNoFrame forbids framing of the response it is attached to.
func CindyNoFrame() gin.HandlerFunc {
	return func(c *gin.Context) {
		setNoFrameHeaders(c)
		c.Next()
	}
}

// IsCindyAuthorizePage reports whether path is the consent page route.
func IsCindyAuthorizePage(path string) bool {
	return strings.TrimSuffix(path, "/") == CindyAuthorizePagePath
}

// CindyAuthorizePageNoFrame adds the no-frame headers when the frontend
// fallback serves the consent page, and does nothing for every other page.
func CindyAuthorizePageNoFrame() gin.HandlerFunc {
	return func(c *gin.Context) {
		if IsCindyAuthorizePage(c.Request.URL.Path) {
			setNoFrameHeaders(c)
		}
		c.Next()
	}
}

// CindyTokenRateLimitConfig returns the per-IP limit for authorization code
// exchange. CINDY_TOKEN_RATE_LIMIT=0 disables the limit. It is separate from
// CRITICAL_RATE_LIMIT so registration and password reset stay strict while a
// classroom behind one IP can sign in together. Codes are single-use and bound
// to PKCE, so a looser limit does not make guessing practical.
func CindyTokenRateLimitConfig() (int, int64) {
	limit := common.GetEnvOrDefault("CINDY_TOKEN_RATE_LIMIT", defaultCindyTokenRateLimit)
	duration := common.GetEnvOrDefault("CINDY_TOKEN_RATE_LIMIT_DURATION", defaultCindyTokenRateLimitDuration)
	if duration <= 0 {
		duration = defaultCindyTokenRateLimitDuration
	}
	return limit, int64(duration)
}

// CindyTokenRateLimit limits POST /api/cindy/token per client IP.
func CindyTokenRateLimit() func(c *gin.Context) {
	limit, duration := CindyTokenRateLimitConfig()
	if limit <= 0 {
		return defNext
	}
	return rateLimitFactory(limit, duration, "CTK")
}
