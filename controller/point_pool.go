package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

type createPointPoolRequest struct {
	Name                  string `json:"name"`
	TotalBudget           int    `json:"total_budget"`
	PerUserQuota          int    `json:"per_user_quota"`
	Models                string `json:"models"`
	ScheduleEnabled       bool   `json:"schedule_enabled"`
	ScheduleDays          string `json:"schedule_days"`
	ScheduleStart         string `json:"schedule_start"`
	ScheduleEnd           string `json:"schedule_end"`
	ScheduleStartAt       int64  `json:"schedule_start_at"`
	ScheduleEndAt         int64  `json:"schedule_end_at"`
	ExpiresAt             int64  `json:"expires_at"`
	AutoCloseOnExpiry     bool   `json:"auto_close_on_expiry"`
	ReclaimClaimedOnClose bool   `json:"reclaim_claimed_on_close"`
	CourseGroupId         int    `json:"course_group_id"`
}

type updatePointPoolStatusRequest struct {
	Status int `json:"status"`
}

type claimPointPoolRequest struct {
	Code string `json:"code"`
}

func pointPoolErrorMessage(err error) string {
	switch {
	case errors.Is(err, model.ErrPointPoolNotFound):
		return "Point pool not found"
	case errors.Is(err, model.ErrPointPoolInactive):
		return "Point pool is paused or closed"
	case errors.Is(err, model.ErrPointPoolExpired):
		return "Point pool has expired"
	case errors.Is(err, model.ErrPointPoolOutsideSchedule):
		return "Point pool is currently outside its open claim window"
	case errors.Is(err, model.ErrPointPoolAlreadyClaimed):
		return "You have already claimed this point pool"
	case errors.Is(err, model.ErrPointPoolExhausted):
		return "Point pool has no remaining budget"
	case errors.Is(err, model.ErrInsufficientTeacherQuota):
		return "Insufficient personal balance to fund this point pool"
	case errors.Is(err, model.ErrPointPoolForbidden):
		return "You do not have permission to manage this point pool"
	case errors.Is(err, model.ErrPointPoolInvalidParameters):
		return "Invalid point pool parameters"
	default:
		return err.Error()
	}
}

func ListPointPools(c *gin.Context) {
	userID := c.GetInt("id")
	role := c.GetInt("role")
	mineOnly := c.Query("mine") == "true" || c.Query("mine") == "1"
	includeAll := role >= common.RoleAdminUser && !mineOnly

	pools, err := model.ListPointPools(userID, includeAll)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    pools,
	})
}

func CreatePointPool(c *gin.Context) {
	var req createPointPoolRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	userID := c.GetInt("id")
	role := c.GetInt("role")
	username := c.GetString("username")

	scheduleEnabled := 0
	if req.ScheduleEnabled {
		scheduleEnabled = 1
	}
	autoCloseOnExpiry := 0
	if req.AutoCloseOnExpiry {
		autoCloseOnExpiry = 1
	}
	reclaimClaimedOnClose := 0
	if req.ReclaimClaimedOnClose {
		reclaimClaimedOnClose = 1
	}

	if err := model.CanBindCourseGroup(req.CourseGroupId, userID, role); err != nil {
		common.ApiErrorT(c, courseGroupErrorMessage(err))
		return
	}

	pool := &model.PointPool{
		CreatorId:             userID,
		CreatorRole:           role,
		CreatorName:           username,
		Name:                  req.Name,
		TotalBudget:           req.TotalBudget,
		PerUserQuota:          req.PerUserQuota,
		Models:                strings.TrimSpace(req.Models),
		ScheduleEnabled:       scheduleEnabled,
		ScheduleDays:          req.ScheduleDays,
		ScheduleStart:         strings.TrimSpace(req.ScheduleStart),
		ScheduleEnd:           strings.TrimSpace(req.ScheduleEnd),
		ScheduleStartAt:       req.ScheduleStartAt,
		ScheduleEndAt:         req.ScheduleEndAt,
		ExpiresAt:             req.ExpiresAt,
		AutoCloseOnExpiry:     autoCloseOnExpiry,
		ReclaimClaimedOnClose: reclaimClaimedOnClose,
		CourseGroupId:         req.CourseGroupId,
	}
	if err := model.CreatePointPool(pool); err != nil {
		common.ApiErrorT(c, pointPoolErrorMessage(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    pool,
	})
}

func UpdatePointPoolStatus(c *gin.Context) {
	poolID, err := strconv.Atoi(c.Param("id"))
	if err != nil || poolID <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	var req updatePointPoolStatusRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	pool, refunded, err := model.UpdatePointPoolStatus(poolID, c.GetInt("id"), c.GetInt("role"), req.Status)
	if err != nil {
		common.ApiErrorT(c, pointPoolErrorMessage(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"pool":     pool,
			"refunded": refunded,
		},
	})
}

func ListPointPoolClaims(c *gin.Context) {
	poolID, err := strconv.Atoi(c.Param("id"))
	if err != nil || poolID <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	pool, err := model.GetPointPoolByID(poolID)
	if err != nil {
		common.ApiErrorT(c, pointPoolErrorMessage(err))
		return
	}
	if c.GetInt("role") < common.RoleAdminUser && pool.CreatorId != c.GetInt("id") {
		common.ApiErrorT(c, "You do not have permission to manage this point pool")
		return
	}
	claims, err := model.ListPointPoolClaims(poolID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    claims,
	})
}

func PreviewPointPoolClaim(c *gin.Context) {
	code := strings.TrimSpace(c.Param("code"))
	pool, err := model.GetPointPoolByCode(code)
	if err != nil {
		common.ApiErrorT(c, pointPoolErrorMessage(err))
		return
	}
	viewerID := c.GetInt("id")
	if ok, mErr := model.CanUserAccessPointPool(pool, viewerID); mErr != nil {
		common.ApiError(c, mErr)
		return
	} else if !ok {
		common.ApiErrorT(c, courseGroupErrorMessage(model.ErrPointPoolNotMember))
		return
	}
	claimed, err := model.HasUserClaimedPointPool(pool.Id, viewerID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	now := time.Now()
	remaining := max(0, pool.TotalBudget-pool.UsedBudget)
	expired := pool.ExpiresAt != 0 && pool.ExpiresAt < now.Unix()
	inWindow := pool.IsClaimWindowOpen(now)
	claimable := pool.Status == model.PointPoolStatusActive && !expired && inWindow && !claimed && remaining >= pool.PerUserQuota

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"id":               pool.Id,
			"name":             pool.Name,
			"claim_code":       pool.ClaimCode,
			"creator_name":     pool.CreatorName,
			"status":           pool.Status,
			"per_user_quota":   pool.PerUserQuota,
			"remaining_budget": remaining,
			"models":           pool.Models,
			"schedule_enabled":  pool.ScheduleEnabled == 1,
			"schedule_days":     pool.ScheduleDays,
			"schedule_start":    pool.ScheduleStart,
			"schedule_end":      pool.ScheduleEnd,
			"schedule_start_at": pool.ScheduleStartAt,
			"schedule_end_at":   pool.ScheduleEndAt,
			"expires_at":       pool.ExpiresAt,
			"course_group_id":  pool.CourseGroupId,
			"already_claimed":  claimed,
			"in_window":        inWindow,
			"expired":          expired,
			"claimable":        claimable,
		},
	})
}

func ClaimPointPool(c *gin.Context) {
	var req claimPointPoolRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	pool, granted, err := model.ClaimPointPoolByCode(req.Code, c.GetInt("id"), c.GetString("username"), time.Now())
	if err != nil {
		common.ApiErrorT(c, pointPoolErrorMessage(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"pool_id":   pool.Id,
			"pool_name": pool.Name,
			"quota":     granted,
		},
	})
}

func ListMyPointPoolClaims(c *gin.Context) {
	claims, err := model.ListUserPointPoolClaims(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    claims,
	})
}

func GetSchoolLedger(c *gin.Context) {
	summary, err := model.GetSchoolLedgerSummary()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    summary,
	})
}

func GetPointPoolAnalytics(c *gin.Context) {
	poolID, _ := strconv.Atoi(strings.TrimSpace(c.Query("pool_id")))
	filterUserID, _ := strconv.Atoi(strings.TrimSpace(c.Query("user_id")))
	startTS, _ := strconv.ParseInt(strings.TrimSpace(c.Query("start_timestamp")), 10, 64)
	endTS, _ := strconv.ParseInt(strings.TrimSpace(c.Query("end_timestamp")), 10, 64)

	if startTS <= 0 && endTS <= 0 {
		now := time.Now()
		endTS = now.Unix()
		startTS = now.AddDate(0, 0, -7).Unix()
	}

	analytics, err := model.GetPointPoolAnalytics(c.GetInt("id"), c.GetInt("role"), poolID, filterUserID, startTS, endTS)
	if err != nil {
		common.ApiErrorT(c, pointPoolErrorMessage(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    analytics,
	})
}
