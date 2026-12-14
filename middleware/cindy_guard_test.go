package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withoutRedis(t *testing.T) {
	t.Helper()
	previous := common.RedisEnabled
	common.RedisEnabled = false
	t.Cleanup(func() { common.RedisEnabled = previous })
}

func TestCindyAuthorizePageNoFrameOnlyOnConsentPage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(CindyAuthorizePageNoFrame())
	r.NoRoute(func(c *gin.Context) { c.String(http.StatusOK, "page") })

	for _, path := range []string{"/cindy/authorize", "/cindy/authorize/"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+"?client_id=x", nil))
		assert.Equal(t, "frame-ancestors 'none'", w.Header().Get("Content-Security-Policy"), path)
		assert.Equal(t, "DENY", w.Header().Get("X-Frame-Options"), path)
	}
	for _, path := range []string{"/", "/console", "/cindy/authorize-other", "/login"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Empty(t, w.Header().Get("Content-Security-Policy"), path)
		assert.Empty(t, w.Header().Get("X-Frame-Options"), path)
	}
}

func TestCindyTokenRateLimitConfig(t *testing.T) {
	t.Setenv("CINDY_TOKEN_RATE_LIMIT", "")
	t.Setenv("CINDY_TOKEN_RATE_LIMIT_DURATION", "")
	limit, duration := CindyTokenRateLimitConfig()
	assert.Equal(t, defaultCindyTokenRateLimit, limit)
	assert.Equal(t, int64(defaultCindyTokenRateLimitDuration), duration)
	assert.GreaterOrEqual(t, limit, 40, "a 40-seat classroom must be able to sign in at once")

	t.Setenv("CINDY_TOKEN_RATE_LIMIT", "3")
	t.Setenv("CINDY_TOKEN_RATE_LIMIT_DURATION", "60")
	limit, duration = CindyTokenRateLimitConfig()
	assert.Equal(t, 3, limit)
	assert.Equal(t, int64(60), duration)
}

func TestCindyTokenRateLimitBlocksAfterLimitInMemory(t *testing.T) {
	gin.SetMode(gin.TestMode)
	withoutRedis(t)
	t.Setenv("CINDY_TOKEN_RATE_LIMIT", "3")
	t.Setenv("CINDY_TOKEN_RATE_LIMIT_DURATION", "60")
	r := gin.New()
	r.POST("/api/cindy/token", CindyTokenRateLimit(), func(c *gin.Context) { c.Status(http.StatusOK) })

	codes := make([]int, 0, 4)
	for i := 0; i < 4; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/cindy/token", nil)
		req.RemoteAddr = "203.0.113.77:1234"
		r.ServeHTTP(w, req)
		codes = append(codes, w.Code)
	}
	require.Equal(t, []int{200, 200, 200, 429}, codes)
}

func TestCindyTokenRateLimitDisabled(t *testing.T) {
	gin.SetMode(gin.TestMode)
	withoutRedis(t)
	t.Setenv("CINDY_TOKEN_RATE_LIMIT", "0")
	r := gin.New()
	r.POST("/api/cindy/token", CindyTokenRateLimit(), func(c *gin.Context) { c.Status(http.StatusOK) })
	for i := 0; i < 50; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/cindy/token", nil)
		req.RemoteAddr = "203.0.113.78:1234"
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusOK, w.Code)
	}
}
