package controller

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Cindy desktop authorization.
//
// A public desktop client (no client secret) obtains a per-device model token
// through the OAuth 2.0 authorization code grant with PKCE S256
// (RFC 6749 §4.1, RFC 7636, RFC 8252 loopback redirect). The browser only ever
// carries the short-lived single-use code; the model token is returned in the
// body of the back-channel token response. User id, group, model access and
// quota are all decided by the server from the approving account.

const (
	cindyCodeTTL           = 60 * time.Second
	cindyUsedCodeRetention = 10 * time.Minute
	cindyMaxStoredCodes    = 10000
	cindyScope             = "models balance"
	cindyDefaultDeviceName = "Cindy desktop"
)

type cindyAuthRequest struct {
	ResponseType        string `json:"response_type" form:"response_type"`
	ClientId            string `json:"client_id" form:"client_id"`
	RedirectUri         string `json:"redirect_uri" form:"redirect_uri"`
	State               string `json:"state" form:"state"`
	CodeChallenge       string `json:"code_challenge" form:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method" form:"code_challenge_method"`
	DeviceName          string `json:"device_name" form:"device_name"`
	Approve             bool   `json:"approve"`
}

type cindyCodeGrant struct {
	userId        int
	redirectUri   string
	codeChallenge string
	deviceName    string
	expiresAt     time.Time
	used          bool
	replayed      bool
	tokenId       int
}

// Codes live in process memory: this is a single-node test deployment. A
// multi-node deployment must move them to Redis or the database.
var cindyCodes = struct {
	sync.Mutex
	grants map[string]*cindyCodeGrant
}{grants: map[string]*cindyCodeGrant{}}

func cindyDesktopAuthEnabled() bool {
	return common.GetEnvOrDefaultBool("CINDY_DESKTOP_AUTH_ENABLED", false)
}

func cindyClientId() string {
	return common.GetEnvOrDefaultString("CINDY_CLIENT_ID", "cindy-desktop")
}

func cindyCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// isCindyLoopbackRedirect accepts only http://127.0.0.1:<port>/callback, the
// loopback redirect of RFC 8252 §7.3, so the code returns to the machine whose
// browser started the flow. "localhost" is rejected (RFC 8252 §8.3).
func isCindyLoopbackRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Opaque != "" {
		return false
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.EscapedPath() != "/callback" {
		return false
	}
	if u.Hostname() != "127.0.0.1" {
		return false
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1024 || port > 65535 {
		return false
	}
	return u.Host == "127.0.0.1:"+strconv.Itoa(port)
}

// isPKCEString checks the RFC 7636 unreserved character set and length.
func isPKCEString(value string, minLen int, maxLen int) bool {
	if len(value) < minLen || len(value) > maxLen {
		return false
	}
	for _, r := range value {
		if r > unicode.MaxASCII {
			return false
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("-._~", r) {
			continue
		}
		return false
	}
	return true
}

// validateCindyAuthRequest checks an authorization request before anything is
// shown or redirected and returns the normalized device name. A request with an
// invalid client or redirect_uri is never redirected to.
func validateCindyAuthRequest(req *cindyAuthRequest) (string, error) {
	if req.ClientId != cindyClientId() {
		return "", errors.New("unknown client_id")
	}
	if !isCindyLoopbackRedirect(req.RedirectUri) {
		return "", errors.New("redirect_uri must be http://127.0.0.1:<port>/callback")
	}
	if req.ResponseType != "code" {
		return "", errors.New("response_type must be code")
	}
	if len(req.State) < 16 || len(req.State) > 256 {
		return "", errors.New("state must be 16 to 256 characters")
	}
	if req.CodeChallengeMethod != "S256" {
		return "", errors.New("code_challenge_method must be S256")
	}
	if len(req.CodeChallenge) != 43 || !isPKCEString(req.CodeChallenge, 43, 43) || strings.ContainsAny(req.CodeChallenge, ".~") {
		return "", errors.New("code_challenge must be a base64url SHA-256 value")
	}
	var name strings.Builder
	kept := 0
	for _, r := range strings.TrimSpace(req.DeviceName) {
		if !unicode.IsPrint(r) {
			continue
		}
		name.WriteRune(r)
		kept++
		if kept >= 40 {
			break
		}
	}
	if name.Len() == 0 {
		return cindyDefaultDeviceName, nil
	}
	return name.String(), nil
}

// CindyAuthorizePreview validates an authorization request for the logged-in
// user and returns what the consent page must show.
func CindyAuthorizePreview(c *gin.Context) {
	if !cindyDesktopAuthEnabled() {
		c.Status(http.StatusNotFound)
		return
	}
	var req cindyAuthRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("invalid authorization request"))
		return
	}
	deviceName, err := validateCindyAuthRequest(&req)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	user, err := model.GetUserById(c.GetInt("id"), false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"site_name":    common.SystemName,
		"site_url":     system_setting.ServerAddress,
		"client_name":  "Cindy",
		"device_name":  deviceName,
		"redirect_uri": req.RedirectUri,
		"scopes":       strings.Fields(cindyScope),
		"user": gin.H{
			"id":           user.Id,
			"username":     user.Username,
			"display_name": user.DisplayName,
		},
	})
}

// CindyAuthorizeDecision records the logged-in user's consent or refusal and
// returns the loopback URL the browser must open. Only a browser session can
// call it (see access token route rules), so a stolen API credential cannot
// approve on the user's behalf.
func CindyAuthorizeDecision(c *gin.Context) {
	if !cindyDesktopAuthEnabled() {
		c.Status(http.StatusNotFound)
		return
	}
	var req cindyAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, errors.New("invalid authorization request"))
		return
	}
	deviceName, err := validateCindyAuthRequest(&req)
	if err != nil {
		common.ApiErrorStatus(c, http.StatusBadRequest, err)
		return
	}
	redirect, _ := url.Parse(req.RedirectUri)
	query := url.Values{"state": {req.State}}
	if !req.Approve {
		query.Set("error", "access_denied")
		redirect.RawQuery = query.Encode()
		common.ApiSuccess(c, gin.H{"redirect_to": redirect.String()})
		return
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		common.ApiErrorStatus(c, http.StatusInternalServerError, errors.New("failed to create authorization code"))
		return
	}
	code := base64.RawURLEncoding.EncodeToString(raw)
	now := time.Now()
	cindyCodes.Lock()
	for hash, grant := range cindyCodes.grants {
		if now.After(grant.expiresAt) {
			delete(cindyCodes.grants, hash)
		}
	}
	if len(cindyCodes.grants) >= cindyMaxStoredCodes {
		cindyCodes.Unlock()
		common.ApiErrorStatus(c, http.StatusServiceUnavailable, errors.New("too many pending authorizations, try again later"))
		return
	}
	cindyCodes.grants[cindyCodeHash(code)] = &cindyCodeGrant{
		userId:        c.GetInt("id"),
		redirectUri:   req.RedirectUri,
		codeChallenge: req.CodeChallenge,
		deviceName:    deviceName,
		expiresAt:     now.Add(cindyCodeTTL),
	}
	cindyCodes.Unlock()

	query.Set("code", code)
	redirect.RawQuery = query.Encode()
	common.SysLog(common.LogText("cindy desktop authorization approved: user=%d device=%q", c.GetInt("id"), deviceName))
	common.ApiSuccess(c, gin.H{"redirect_to": redirect.String()})
}

func cindyOAuthError(c *gin.Context, status int, code string, description string) {
	c.JSON(status, gin.H{"error": code, "error_description": description})
}

// CindyExchangeToken redeems an authorization code (form-encoded, RFC 6749
// §4.1.3) and issues a model token bound to the approving user and device.
func CindyExchangeToken(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	if !cindyDesktopAuthEnabled() {
		cindyOAuthError(c, http.StatusNotFound, "invalid_request", "desktop authorization is disabled")
		return
	}
	if c.PostForm("grant_type") != "authorization_code" {
		cindyOAuthError(c, http.StatusBadRequest, "unsupported_grant_type", "grant_type must be authorization_code")
		return
	}
	if c.PostForm("client_id") != cindyClientId() {
		cindyOAuthError(c, http.StatusUnauthorized, "invalid_client", "unknown client_id")
		return
	}
	code := c.PostForm("code")
	verifier := c.PostForm("code_verifier")
	redirectUri := c.PostForm("redirect_uri")
	if code == "" || !isPKCEString(verifier, 43, 128) {
		cindyOAuthError(c, http.StatusBadRequest, "invalid_request", "code and a valid code_verifier are required")
		return
	}

	// Every redemption attempt consumes the code, so a wrong verifier cannot
	// be retried against the same code.
	now := time.Now()
	cindyCodes.Lock()
	grant := cindyCodes.grants[cindyCodeHash(code)]
	if grant == nil || (!grant.used && now.After(grant.expiresAt)) {
		cindyCodes.Unlock()
		cindyOAuthError(c, http.StatusBadRequest, "invalid_grant", "authorization code is invalid or expired")
		return
	}
	if grant.used {
		// RFC 6749 §4.1.2: a reused code revokes what it already issued.
		grant.replayed = true
		revokeTokenId, revokeUserId := grant.tokenId, grant.userId
		grant.tokenId = 0
		cindyCodes.Unlock()
		if revokeTokenId > 0 {
			if err := model.DeleteTokenById(revokeTokenId, revokeUserId); err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				common.SysError(common.LogText("cindy desktop: failed to revoke token after code replay: %s", err.Error()))
			}
		}
		common.SysLog(common.LogText("cindy desktop authorization code replay rejected: user=%d", revokeUserId))
		cindyOAuthError(c, http.StatusBadRequest, "invalid_grant", "authorization code has already been used")
		return
	}
	grant.used = true
	grant.expiresAt = now.Add(cindyUsedCodeRetention)
	cindyCodes.Unlock()

	challenge := sha256.Sum256([]byte(verifier))
	expected := base64.RawURLEncoding.EncodeToString(challenge[:])
	if subtle.ConstantTimeCompare([]byte(expected), []byte(grant.codeChallenge)) != 1 {
		cindyOAuthError(c, http.StatusBadRequest, "invalid_grant", "code_verifier does not match code_challenge")
		return
	}
	if redirectUri != grant.redirectUri {
		cindyOAuthError(c, http.StatusBadRequest, "invalid_grant", "redirect_uri does not match the authorization request")
		return
	}

	user, err := model.GetUserById(grant.userId, false)
	if err != nil {
		cindyOAuthError(c, http.StatusBadRequest, "invalid_grant", "the approving account no longer exists")
		return
	}
	if user.Status != common.UserStatusEnabled {
		cindyOAuthError(c, http.StatusForbidden, "account_disabled", "the approving account is disabled")
		return
	}
	count, err := model.CountUserTokens(user.Id)
	if err != nil {
		cindyOAuthError(c, http.StatusInternalServerError, "server_error", "failed to issue credential")
		return
	}
	if int(count) >= operation_setting.GetMaxUserTokens() {
		cindyOAuthError(c, http.StatusConflict, "token_limit_reached", "the account has reached its maximum number of API keys")
		return
	}
	key, err := common.GenerateKey()
	if err != nil {
		cindyOAuthError(c, http.StatusInternalServerError, "server_error", "failed to issue credential")
		return
	}
	ttl := time.Duration(common.GetEnvOrDefault("CINDY_TOKEN_TTL_DAYS", 30)) * 24 * time.Hour
	nowTs := common.GetTimestamp()
	tokenName := []rune("Cindy · " + grant.deviceName)
	token := model.Token{
		UserId:       user.Id,
		Name:         string(tokenName[:min(50, len(tokenName))]),
		Key:          key,
		Status:       common.TokenStatusEnabled,
		CreatedTime:  nowTs,
		AccessedTime: nowTs,
		ExpiredTime:  nowTs + int64(ttl.Seconds()),
		// The user's own quota bounds spending; the token adds no second limit.
		UnlimitedQuota:      true,
		AllowUserQuotaQuery: true,
	}
	if err := token.Insert(); err != nil {
		cindyOAuthError(c, http.StatusInternalServerError, "server_error", "failed to issue credential")
		return
	}

	cindyCodes.Lock()
	replayed := grant.replayed
	if !replayed {
		grant.tokenId = token.Id
	}
	cindyCodes.Unlock()
	if replayed {
		_ = token.Delete()
		cindyOAuthError(c, http.StatusBadRequest, "invalid_grant", "authorization code has already been used")
		return
	}
	common.SysLog(common.LogText("cindy desktop credential issued: user=%d token_id=%d", user.Id, token.Id))
	c.JSON(http.StatusOK, gin.H{
		"access_token": "sk-" + key,
		"token_type":   "Bearer",
		"expires_in":   int64(ttl.Seconds()),
		"scope":        cindyScope,
	})
}

func cindyCredentialError(c *gin.Context, status int, code string, message string) {
	c.JSON(status, gin.H{"success": false, "error": gin.H{"code": code, "message": message}})
}

func cindyBearerKey(c *gin.Context) string {
	raw, ok := strings.CutPrefix(strings.TrimSpace(c.GetHeader("Authorization")), "Bearer ")
	if !ok {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(raw), "sk-")
}

// CindyAccount returns site, identity and balance for a model token, or a
// stable error code explaining why the credential cannot be used.
func CindyAccount(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !cindyDesktopAuthEnabled() {
		c.Status(http.StatusNotFound)
		return
	}
	key := cindyBearerKey(c)
	if key == "" {
		cindyCredentialError(c, http.StatusUnauthorized, "credential_missing", "Bearer credential required")
		return
	}
	token, err := model.GetTokenByKey(key, true)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		cindyCredentialError(c, http.StatusUnauthorized, "credential_revoked", "the credential was revoked or does not exist")
		return
	}
	if err != nil {
		cindyCredentialError(c, http.StatusInternalServerError, "server_error", "failed to read credential")
		return
	}
	if token.Status == common.TokenStatusExpired || (token.ExpiredTime != -1 && token.ExpiredTime < common.GetTimestamp()) {
		cindyCredentialError(c, http.StatusUnauthorized, "credential_expired", "the credential has expired; authorize this device again")
		return
	}
	if token.Status != common.TokenStatusEnabled {
		cindyCredentialError(c, http.StatusUnauthorized, "credential_disabled", "the credential is disabled")
		return
	}
	user, err := model.GetUserById(token.UserId, false)
	if err != nil {
		cindyCredentialError(c, http.StatusUnauthorized, "credential_revoked", "the account for this credential no longer exists")
		return
	}
	if user.Status != common.UserStatusEnabled {
		cindyCredentialError(c, http.StatusForbidden, "account_disabled", "the account is disabled")
		return
	}
	quota, err := model.GetUserQuota(user.Id, false)
	if err != nil {
		cindyCredentialError(c, http.StatusInternalServerError, "server_error", "failed to read balance")
		return
	}
	usedQuota, err := model.GetUserUsedQuota(user.Id)
	if err != nil {
		cindyCredentialError(c, http.StatusInternalServerError, "server_error", "failed to read balance")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"site": gin.H{"name": common.SystemName, "url": system_setting.ServerAddress},
			"user": gin.H{
				"id":           user.Id,
				"username":     user.Username,
				"display_name": user.DisplayName,
				"group":        user.Group,
			},
			// quota is the account balance in the site's internal quota unit,
			// the same number as user_quota.total_available of /api/usage/token/.
			"balance": gin.H{
				"quota":              quota,
				"used_quota":         usedQuota,
				"quota_exhausted":    quota <= 0,
				"unit":               "quota",
				"quota_per_unit":     common.QuotaPerUnit,
				"quota_display_type": operation_setting.GetQuotaDisplayType(),
			},
			"credential": gin.H{
				"token_id":   token.Id,
				"name":       token.Name,
				"expires_at": token.ExpiredTime,
			},
		},
	})
}

// CindyRevoke deletes the presented model token (RFC 7009 semantics: an
// unknown token is already revoked). Other devices keep their own tokens.
func CindyRevoke(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !cindyDesktopAuthEnabled() {
		c.Status(http.StatusNotFound)
		return
	}
	key := cindyBearerKey(c)
	if key == "" {
		cindyCredentialError(c, http.StatusUnauthorized, "credential_missing", "Bearer credential required")
		return
	}
	token, err := model.GetTokenByKey(key, true)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusOK, gin.H{"success": true, "revoked": true})
		return
	}
	if err != nil {
		cindyCredentialError(c, http.StatusInternalServerError, "server_error", "failed to read credential")
		return
	}
	if err := token.Delete(); err != nil {
		cindyCredentialError(c, http.StatusInternalServerError, "server_error", "failed to revoke credential")
		return
	}
	common.SysLog(common.LogText("cindy desktop credential revoked: user=%d token_id=%d", token.UserId, token.Id))
	c.JSON(http.StatusOK, gin.H{"success": true, "revoked": true})
}
