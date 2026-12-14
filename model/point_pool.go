package model

import (
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"gorm.io/gorm"
)

const (
	PointPoolStatusActive = 1
	PointPoolStatusPaused = 2
	PointPoolStatusClosed = 3
)

var (
	ErrPointPoolNotFound          = errors.New("point pool not found")
	ErrPointPoolInactive          = errors.New("point pool is not active")
	ErrPointPoolExpired           = errors.New("point pool has expired")
	ErrPointPoolOutsideSchedule   = errors.New("point pool is outside its open claim window")
	ErrPointPoolAlreadyClaimed    = errors.New("you have already claimed this point pool")
	ErrPointPoolExhausted         = errors.New("point pool budget is exhausted")
	ErrInsufficientTeacherQuota   = errors.New("insufficient personal quota to create this point pool")
	ErrPointPoolInvalidParameters = errors.New("invalid point pool parameters")
	ErrPointPoolForbidden         = errors.New("not allowed to manage this point pool")
)

type PointPool struct {
	Id                    int            `json:"id" gorm:"primaryKey"`
	CreatorId             int            `json:"creator_id" gorm:"index;not null"`
	CreatorRole           int            `json:"creator_role" gorm:"not null"`
	CreatorName           string         `json:"creator_name" gorm:"type:varchar(128)"`
	Name                  string         `json:"name" gorm:"type:varchar(128);index;not null"`
	ClaimCode             string         `json:"claim_code" gorm:"type:varchar(32);uniqueIndex;not null"`
	Status                int            `json:"status" gorm:"index;not null"`
	TotalBudget           int            `json:"total_budget" gorm:"not null"`
	UsedBudget            int            `json:"used_budget" gorm:"not null"`
	PerUserQuota          int            `json:"per_user_quota" gorm:"not null"`
	Models                string         `json:"models" gorm:"type:text"`
	ScheduleEnabled       int            `json:"schedule_enabled" gorm:"not null"`
	ScheduleDays          string         `json:"schedule_days" gorm:"type:varchar(32)"`
	ScheduleStart         string         `json:"schedule_start" gorm:"type:varchar(8)"`
	ScheduleEnd           string         `json:"schedule_end" gorm:"type:varchar(8)"`
	ScheduleStartAt       int64          `json:"schedule_start_at" gorm:"bigint;not null;default:0"`
	ScheduleEndAt         int64          `json:"schedule_end_at" gorm:"bigint;not null;default:0"`
	ExpiresAt             int64          `json:"expires_at" gorm:"bigint;index"`
	AutoCloseOnExpiry     int            `json:"auto_close_on_expiry" gorm:"not null;default:0"`
	ReclaimClaimedOnClose int            `json:"reclaim_claimed_on_close" gorm:"not null;default:0"`
	CourseGroupId         int            `json:"course_group_id" gorm:"index;not null;default:0"`
	CreatedTime           int64          `json:"created_time" gorm:"bigint;not null"`
	UpdatedTime           int64          `json:"updated_time" gorm:"bigint;not null"`
	DeletedAt             gorm.DeletedAt `json:"-" gorm:"index"`
	ClaimCount            int64          `json:"claim_count" gorm:"-:all"`
}

type PointPoolClaim struct {
	Id          int    `json:"id" gorm:"primaryKey"`
	PoolId      int    `json:"pool_id" gorm:"uniqueIndex:idx_pool_claim_user;index;not null"`
	UserId      int    `json:"user_id" gorm:"uniqueIndex:idx_pool_claim_user;index;not null"`
	Username    string `json:"username" gorm:"type:varchar(128)"`
	Quota       int    `json:"quota" gorm:"not null"`
	ClaimedTime int64  `json:"claimed_time" gorm:"bigint;not null"`
}

type UserPointPoolClaimView struct {
	Id          int    `json:"id"`
	PoolId      int    `json:"pool_id"`
	PoolName    string `json:"pool_name"`
	ClaimCode   string `json:"claim_code"`
	Quota       int    `json:"quota"`
	ClaimedTime int64  `json:"claimed_time"`
}

type SchoolLedgerSummary struct {
	TotalUserQuota     int64 `json:"total_user_quota"`
	TotalUserUsed      int64 `json:"total_user_used"`
	TotalPoolBudget    int64 `json:"total_pool_budget"`
	TotalPoolClaimed   int64 `json:"total_pool_claimed"`
	TotalPoolUnclaimed int64 `json:"total_pool_unclaimed"`
	TotalReclaimed     int64 `json:"total_reclaimed"`
	ActivePoolCount    int64 `json:"active_pool_count"`
	PausedPoolCount    int64 `json:"paused_pool_count"`
	TotalUserCount     int64 `json:"total_user_count"`
	TeacherCount       int64 `json:"teacher_count"`
	StudentCount       int64 `json:"student_count"`
}

// Short, read-aloud-friendly claim code: 6 chars, no 0/O/1/I/L ambiguity, so a
// teacher can say it or write it on the board and students type it directly.
const pointPoolCodeAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func generatePointPoolCode() (string, error) {
	const n = 6
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, n)
	for i, b := range buf {
		out[i] = pointPoolCodeAlphabet[int(b)%len(pointPoolCodeAlphabet)]
	}
	return string(out), nil
}

func generateUniquePointPoolCode() (string, error) {
	for i := 0; i < 8; i++ {
		code, err := generatePointPoolCode()
		if err != nil {
			return "", err
		}
		var cnt int64
		if err := DB.Model(&PointPool{}).Where("claim_code = ?", code).Count(&cnt).Error; err != nil {
			return "", err
		}
		if cnt == 0 {
			return code, nil
		}
	}
	return "", errors.New("failed to generate a unique point pool code")
}

func parseClockMinutes(clock string) (int, bool) {
	hourStr, minStr, ok := strings.Cut(strings.TrimSpace(clock), ":")
	if !ok {
		return 0, false
	}
	hour, err := strconv.Atoi(hourStr)
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(minStr)
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

func normalizeScheduleDays(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", ErrPointPoolInvalidParameters
	}
	seen := make([]int, 0, 7)
	for token := range strings.SplitSeq(raw, ",") {
		part := strings.TrimSpace(token)
		if part == "" {
			continue
		}
		day, err := strconv.Atoi(part)
		if err != nil || day < 0 || day > 6 {
			return "", ErrPointPoolInvalidParameters
		}
		if !slices.Contains(seen, day) {
			seen = append(seen, day)
		}
	}
	if len(seen) == 0 {
		return "", ErrPointPoolInvalidParameters
	}
	slices.Sort(seen)
	parts := make([]string, len(seen))
	for i, day := range seen {
		parts[i] = strconv.Itoa(day)
	}
	return strings.Join(parts, ","), nil
}

// IsClaimWindowOpen reports whether t falls inside the pool's configured open
// claim schedule. Supports absolute date-time range (ScheduleStartAt..ScheduleEndAt)
// as well as legacy weekday + daily clock windows.
func (p *PointPool) IsClaimWindowOpen(t time.Time) bool {
	if p.ScheduleEnabled == 0 {
		return true
	}
	if p.ScheduleStartAt > 0 || p.ScheduleEndAt > 0 {
		if p.ScheduleStartAt <= 0 || p.ScheduleEndAt <= p.ScheduleStartAt {
			return false
		}
		ts := t.Unix()
		return ts >= p.ScheduleStartAt && ts <= p.ScheduleEndAt
	}
	weekday := strconv.Itoa(int(t.Weekday()))
	dayMatched := false
	for token := range strings.SplitSeq(p.ScheduleDays, ",") {
		if strings.TrimSpace(token) == weekday {
			dayMatched = true
			break
		}
	}
	if !dayMatched {
		return false
	}
	startMin, okStart := parseClockMinutes(p.ScheduleStart)
	endMin, okEnd := parseClockMinutes(p.ScheduleEnd)
	if !okStart || !okEnd {
		return false
	}
	nowMin := t.Hour()*60 + t.Minute()
	if startMin <= endMin {
		return nowMin >= startMin && nowMin <= endMin
	}
	return nowMin >= startMin || nowMin <= endMin
}

func ValidateAndNormalizePointPool(pool *PointPool) error {
	pool.Name = strings.TrimSpace(pool.Name)
	if pool.Name == "" || len([]rune(pool.Name)) > 100 {
		return ErrPointPoolInvalidParameters
	}
	if pool.TotalBudget <= 0 || pool.PerUserQuota <= 0 || pool.PerUserQuota > pool.TotalBudget {
		return ErrPointPoolInvalidParameters
	}
	if err := common.ValidateWalletQuota(pool.TotalBudget); err != nil {
		return ErrPointPoolInvalidParameters
	}
	if pool.ScheduleEnabled != 0 {
		pool.ScheduleEnabled = 1
		if pool.ScheduleStartAt > 0 || pool.ScheduleEndAt > 0 {
			if pool.ScheduleStartAt <= 0 || pool.ScheduleEndAt <= pool.ScheduleStartAt {
				return ErrPointPoolInvalidParameters
			}
			if pool.ExpiresAt > 0 && pool.ScheduleStartAt >= pool.ExpiresAt {
				return ErrPointPoolInvalidParameters
			}
			pool.ScheduleDays = ""
			pool.ScheduleStart = ""
			pool.ScheduleEnd = ""
		} else {
			normalizedDays, err := normalizeScheduleDays(pool.ScheduleDays)
			if err != nil {
				return err
			}
			pool.ScheduleDays = normalizedDays
			if _, ok := parseClockMinutes(pool.ScheduleStart); !ok {
				return ErrPointPoolInvalidParameters
			}
			if _, ok := parseClockMinutes(pool.ScheduleEnd); !ok {
				return ErrPointPoolInvalidParameters
			}
			pool.ScheduleStartAt = 0
			pool.ScheduleEndAt = 0
		}
	} else {
		pool.ScheduleDays = ""
		pool.ScheduleStart = ""
		pool.ScheduleEnd = ""
		pool.ScheduleStartAt = 0
		pool.ScheduleEndAt = 0
	}
	if pool.ExpiresAt > 0 && pool.AutoCloseOnExpiry != 0 {
		pool.AutoCloseOnExpiry = 1
	} else {
		pool.AutoCloseOnExpiry = 0
	}
	if pool.ReclaimClaimedOnClose != 0 {
		pool.ReclaimClaimedOnClose = 1
	}
	return nil
}

func CreatePointPool(pool *PointPool) error {
	if err := ValidateAndNormalizePointPool(pool); err != nil {
		return err
	}
	if pool.ClaimCode == "" {
		code, err := generateUniquePointPoolCode()
		if err != nil {
			return err
		}
		pool.ClaimCode = code
	}
	now := common.GetTimestamp()
	pool.Status = PointPoolStatusActive
	pool.UsedBudget = 0
	pool.CreatedTime = now
	pool.UpdatedTime = now

	isTeacherFunded := pool.CreatorRole < common.RoleAdminUser
	err := DB.Transaction(func(tx *gorm.DB) error {
		if isTeacherFunded {
			res := tx.Model(&User{}).
				Where("id = ? AND quota >= ?", pool.CreatorId, pool.TotalBudget).
				Update("quota", gorm.Expr("quota - ?", pool.TotalBudget))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return ErrInsufficientTeacherQuota
			}
		}
		return tx.Create(pool).Error
	})
	if err != nil {
		return err
	}
	if isTeacherFunded {
		if cacheErr := cacheDecrUserQuota(pool.CreatorId, int64(pool.TotalBudget)); cacheErr != nil {
			common.SysLog(common.LogText("failed to sync point pool creation debit to user quota cache: %s", cacheErr.Error()))
		}
		RecordLog(pool.CreatorId, LogTypeManage, common.NewMessage(
			"Allocated {{quota}} from personal balance to point pool {{name}}",
			map[string]any{"quota": logger.FormatQuota(pool.TotalBudget), "name": pool.Name},
		))
	}
	return nil
}

func ListPointPools(creatorID int, includeAll bool) ([]*PointPool, error) {
	query := DB.Model(&PointPool{}).Order("id desc")
	if !includeAll {
		query = query.Where("creator_id = ?", creatorID)
	}
	var pools []*PointPool
	if err := query.Find(&pools).Error; err != nil {
		return nil, err
	}
	if len(pools) == 0 {
		return pools, nil
	}
	ids := make([]int, len(pools))
	for i, p := range pools {
		ids[i] = p.Id
	}
	type countRow struct {
		PoolId int
		Cnt    int64
	}
	var rows []countRow
	if err := DB.Model(&PointPoolClaim{}).
		Select("pool_id, count(*) as cnt").
		Where("pool_id IN ?", ids).
		Group("pool_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	counts := make(map[int]int64, len(rows))
	for _, r := range rows {
		counts[r.PoolId] = r.Cnt
	}
	for _, p := range pools {
		p.ClaimCount = counts[p.Id]
	}
	return pools, nil
}

func GetPointPoolByID(id int) (*PointPool, error) {
	var pool PointPool
	if err := DB.Where("id = ?", id).First(&pool).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPointPoolNotFound
		}
		return nil, err
	}
	var cnt int64
	_ = DB.Model(&PointPoolClaim{}).Where("pool_id = ?", pool.Id).Count(&cnt).Error
	pool.ClaimCount = cnt
	return &pool, nil
}

func GetPointPoolByCode(code string) (*PointPool, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, ErrPointPoolNotFound
	}
	var pool PointPool
	if err := DB.Where("claim_code = ?", code).First(&pool).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPointPoolNotFound
		}
		return nil, err
	}
	var cnt int64
	_ = DB.Model(&PointPoolClaim{}).Where("pool_id = ?", pool.Id).Count(&cnt).Error
	pool.ClaimCount = cnt
	return &pool, nil
}

func HasUserClaimedPointPool(poolID int, userID int) (bool, error) {
	var cnt int64
	if err := DB.Model(&PointPoolClaim{}).Where("pool_id = ? AND user_id = ?", poolID, userID).Count(&cnt).Error; err != nil {
		return false, err
	}
	return cnt > 0, nil
}

type poolReclaimEntry struct {
	userID int
	amount int
}

// reclaimClaimedUnusedWithinTx pulls each claimant's still-unused granted quota
// back out of their account, capped at what they currently hold (so it never
// goes negative and never exceeds what the pool granted them). Students in this
// deployment only ever hold pool-granted quota, so their remaining balance is
// the unused pool portion. Returns the total reclaimed plus per-student entries
// for post-commit cache sync and logging.
func reclaimClaimedUnusedWithinTx(tx *gorm.DB, poolID int) (int, []poolReclaimEntry, error) {
	var claims []PointPoolClaim
	if err := tx.Where("pool_id = ?", poolID).Find(&claims).Error; err != nil {
		return 0, nil, err
	}
	total := 0
	entries := make([]poolReclaimEntry, 0, len(claims))
	for _, cl := range claims {
		if cl.Quota <= 0 {
			continue
		}
		var u User
		if err := lockForUpdate(tx).Where("id = ?", cl.UserId).First(&u).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return 0, nil, err
		}
		amount := cl.Quota
		if u.Quota < amount {
			amount = u.Quota
		}
		if amount <= 0 {
			continue
		}
		res := tx.Model(&User{}).
			Where("id = ? AND quota >= ?", cl.UserId, amount).
			Update("quota", gorm.Expr("quota - ?", amount))
		if res.Error != nil {
			return 0, nil, res.Error
		}
		if res.RowsAffected == 0 {
			continue
		}
		total += amount
		entries = append(entries, poolReclaimEntry{userID: cl.UserId, amount: amount})
	}
	return total, entries, nil
}

// UpdatePointPoolStatus transitions a pool's status. Closing a teacher-funded
// pool atomically refunds any unspent budget back to the creator's account.
func UpdatePointPoolStatus(poolID int, actorID int, actorRole int, newStatus int) (*PointPool, int, error) {
	if newStatus != PointPoolStatusActive && newStatus != PointPoolStatusPaused && newStatus != PointPoolStatusClosed {
		return nil, 0, ErrPointPoolInvalidParameters
	}
	var updated *PointPool
	refunded := 0
	var reclaimEntries []poolReclaimEntry
	err := DB.Transaction(func(tx *gorm.DB) error {
		pool := &PointPool{}
		if err := lockForUpdate(tx).Where("id = ?", poolID).First(pool).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPointPoolNotFound
			}
			return err
		}
		if actorRole < common.RoleAdminUser && pool.CreatorId != actorID {
			return ErrPointPoolForbidden
		}
		if pool.Status == PointPoolStatusClosed {
			return ErrPointPoolInactive
		}
		now := common.GetTimestamp()
		res := tx.Model(&PointPool{}).
			Where("id = ? AND status = ?", pool.Id, pool.Status).
			Updates(map[string]any{
				"status":       newStatus,
				"updated_time": now,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrPointPoolInactive
		}
		pool.Status = newStatus
		pool.UpdatedTime = now

		if newStatus == PointPoolStatusClosed && pool.CreatorRole < common.RoleAdminUser {
			reclaimed := 0
			if pool.ReclaimClaimedOnClose == 1 {
				r, ents, rErr := reclaimClaimedUnusedWithinTx(tx, pool.Id)
				if rErr != nil {
					return rErr
				}
				reclaimed = r
				reclaimEntries = ents
			}
			back := (pool.TotalBudget - pool.UsedBudget) + reclaimed
			if back > 0 {
				if err := creditTopUpQuota(tx, pool.CreatorId, back, nil); err != nil {
					return err
				}
				refunded = back
			}
		}
		updated = pool
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	if refunded > 0 {
		syncCreditUserQuotaCache(updated.CreatorId, refunded, common.LogText("point pool refund"))
		RecordLog(updated.CreatorId, LogTypeTopup, common.NewMessage(
			"Refunded {{quota}} unused budget from closed point pool {{name}}",
			map[string]any{"quota": logger.FormatQuota(refunded), "name": updated.Name},
		))
	}
	for _, e := range reclaimEntries {
		if cErr := cacheDecrUserQuota(e.userID, int64(e.amount)); cErr != nil {
			common.SysLog(common.LogText("failed to sync point pool reclaim debit to user quota cache: %s", cErr.Error()))
		}
		RecordLog(e.userID, LogTypeManage, common.NewMessage(
			"Returned {{quota}} unused budget to the teacher when point pool {{name}} ended",
			map[string]any{"quota": logger.FormatQuota(e.amount), "name": updated.Name},
		))
	}
	return updated, refunded, nil
}

func ClaimPointPoolByCode(code string, userID int, username string, nowTime time.Time) (*PointPool, int, error) {
	code = strings.TrimSpace(code)
	if code == "" || userID <= 0 {
		return nil, 0, ErrPointPoolInvalidParameters
	}
	var claimedPool *PointPool
	var granted int
	nowTs := nowTime.Unix()

	err := DB.Transaction(func(tx *gorm.DB) error {
		pool := &PointPool{}
		if err := lockForUpdate(tx).Where("claim_code = ?", code).First(pool).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPointPoolNotFound
			}
			return err
		}
		if pool.CourseGroupId != 0 && pool.CreatorId != userID {
			member, err := isCourseGroupMember(tx, pool.CourseGroupId, userID)
			if err != nil {
				return err
			}
			if !member {
				return ErrPointPoolNotMember
			}
		}
		if pool.Status != PointPoolStatusActive {
			return ErrPointPoolInactive
		}
		if pool.ExpiresAt != 0 && pool.ExpiresAt < nowTs {
			return ErrPointPoolExpired
		}
		if !pool.IsClaimWindowOpen(nowTime) {
			return ErrPointPoolOutsideSchedule
		}
		var existing int64
		if err := tx.Model(&PointPoolClaim{}).Where("pool_id = ? AND user_id = ?", pool.Id, userID).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			return ErrPointPoolAlreadyClaimed
		}
		if pool.TotalBudget-pool.UsedBudget < pool.PerUserQuota {
			return ErrPointPoolExhausted
		}

		res := tx.Model(&PointPool{}).
			Where("id = ? AND status = ? AND used_budget + ? <= total_budget", pool.Id, PointPoolStatusActive, pool.PerUserQuota).
			Updates(map[string]any{
				"used_budget":  gorm.Expr("used_budget + ?", pool.PerUserQuota),
				"updated_time": nowTs,
			})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrPointPoolExhausted
		}

		claim := &PointPoolClaim{
			PoolId:      pool.Id,
			UserId:      userID,
			Username:    username,
			Quota:       pool.PerUserQuota,
			ClaimedTime: nowTs,
		}
		if err := tx.Create(claim).Error; err != nil {
			return ErrPointPoolAlreadyClaimed
		}
		if err := creditTopUpQuota(tx, userID, pool.PerUserQuota, nil); err != nil {
			return err
		}
		pool.UsedBudget += pool.PerUserQuota
		pool.UpdatedTime = nowTs
		claimedPool = pool
		granted = pool.PerUserQuota
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	syncCreditUserQuotaCache(userID, granted, common.LogText("point pool claim"))
	RecordLog(userID, LogTypeTopup, common.NewMessage(
		"Claimed {{quota}} from point pool {{name}}",
		map[string]any{"quota": logger.FormatQuota(granted), "name": claimedPool.Name},
	))
	return claimedPool, granted, nil
}

func ListPointPoolClaims(poolID int) ([]*PointPoolClaim, error) {
	var claims []*PointPoolClaim
	if err := DB.Where("pool_id = ?", poolID).Order("id desc").Limit(200).Find(&claims).Error; err != nil {
		return nil, err
	}
	return claims, nil
}

func ListUserPointPoolClaims(userID int) ([]*UserPointPoolClaimView, error) {
	var claims []*PointPoolClaim
	if err := DB.Where("user_id = ?", userID).Order("id desc").Limit(100).Find(&claims).Error; err != nil {
		return nil, err
	}
	if len(claims) == 0 {
		return []*UserPointPoolClaimView{}, nil
	}
	poolIDs := make([]int, len(claims))
	for i, c := range claims {
		poolIDs[i] = c.PoolId
	}
	var pools []*PointPool
	if err := DB.Unscoped().Where("id IN ?", poolIDs).Find(&pools).Error; err != nil {
		return nil, err
	}
	poolMap := make(map[int]*PointPool, len(pools))
	for _, p := range pools {
		poolMap[p.Id] = p
	}
	result := make([]*UserPointPoolClaimView, 0, len(claims))
	for _, c := range claims {
		view := &UserPointPoolClaimView{
			Id:          c.Id,
			PoolId:      c.PoolId,
			Quota:       c.Quota,
			ClaimedTime: c.ClaimedTime,
		}
		if p, ok := poolMap[c.PoolId]; ok {
			view.PoolName = p.Name
			view.ClaimCode = p.ClaimCode
		} else {
			view.PoolName = fmt.Sprintf("#%d", c.PoolId)
		}
		result = append(result, view)
	}
	return result, nil
}

func GetSchoolLedgerSummary() (*SchoolLedgerSummary, error) {
	summary := &SchoolLedgerSummary{}

	type userAgg struct {
		TotalQuota int64
		TotalUsed  int64
		TotalCount int64
	}
	var ua userAgg
	if err := DB.Model(&User{}).
		Select("COALESCE(SUM(quota), 0) as total_quota, COALESCE(SUM(used_quota), 0) as total_used, COUNT(*) as total_count").
		Scan(&ua).Error; err != nil {
		return nil, err
	}
	summary.TotalUserQuota = ua.TotalQuota
	summary.TotalUserUsed = ua.TotalUsed
	summary.TotalUserCount = ua.TotalCount

	if err := DB.Model(&User{}).Where("role = ?", common.RoleTeacherUser).Count(&summary.TeacherCount).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&User{}).Where("role = ?", common.RoleCommonUser).Count(&summary.StudentCount).Error; err != nil {
		return nil, err
	}

	var pools []*PointPool
	if err := DB.Model(&PointPool{}).Find(&pools).Error; err != nil {
		return nil, err
	}
	for _, p := range pools {
		switch p.Status {
		case PointPoolStatusActive:
			summary.ActivePoolCount++
			summary.TotalPoolBudget += int64(p.TotalBudget)
			summary.TotalPoolClaimed += int64(p.UsedBudget)
		case PointPoolStatusPaused:
			summary.PausedPoolCount++
			summary.TotalPoolBudget += int64(p.TotalBudget)
			summary.TotalPoolClaimed += int64(p.UsedBudget)
		case PointPoolStatusClosed:
			rem := max(0, p.TotalBudget-p.UsedBudget)
			summary.TotalReclaimed += int64(rem)
		}
	}
	summary.TotalPoolUnclaimed = max(0, summary.TotalPoolBudget-summary.TotalPoolClaimed)
	return summary, nil
}

type AnalyticsUserOption struct {
	UserId   int    `json:"user_id"`
	Username string `json:"username"`
}

type PointPoolAnalytics struct {
	PromptTokens     int64                 `json:"prompt_tokens"`
	CompletionTokens int64                 `json:"completion_tokens"`
	TotalTokens      int64                 `json:"total_tokens"`
	SuccessRequests  int64                 `json:"success_requests"`
	ErrorRequests    int64                 `json:"error_requests"`
	TotalRequests    int64                 `json:"total_requests"`
	ConsumedQuota    int64                 `json:"consumed_quota"`
	ActiveUsers      int64                 `json:"active_users"`
	PeriodPools      []*PointPool          `json:"period_pools"`
	PoolOptions      []*PointPool          `json:"pool_options"`
	UserOptions      []AnalyticsUserOption `json:"user_options"`
}

func GetPointPoolAnalytics(actorID int, actorRole int, poolID int, filterUserID int, startTS int64, endTS int64) (*PointPoolAnalytics, error) {
	isAdmin := actorRole >= common.RoleAdminUser
	allPools, err := ListPointPools(actorID, isAdmin)
	if err != nil {
		return nil, err
	}

	result := &PointPoolAnalytics{
		PeriodPools: []*PointPool{},
		PoolOptions: allPools,
		UserOptions: []AnalyticsUserOption{},
	}

	var targetPools []*PointPool
	if poolID > 0 {
		for _, p := range allPools {
			if p.Id == poolID {
				targetPools = append(targetPools, p)
				break
			}
		}
		if len(targetPools) == 0 {
			return nil, ErrPointPoolForbidden
		}
	} else {
		targetPools = allPools
	}

	// Pools whose lifecycle overlaps [startTS, endTS]
	for _, p := range targetPools {
		if endTS > 0 && p.CreatedTime > endTS {
			continue
		}
		if startTS > 0 && p.Status == PointPoolStatusClosed && p.UpdatedTime < startTS {
			continue
		}
		result.PeriodPools = append(result.PeriodPools, p)
	}

	// Collect allowed user options & scope
	var scopedUserIDs []int
	needUserScope := !isAdmin || poolID > 0

	if needUserScope {
		if len(targetPools) > 0 {
			poolIDs := make([]int, len(targetPools))
			for i, p := range targetPools {
				poolIDs[i] = p.Id
			}
			var claims []PointPoolClaim
			if err := DB.Model(&PointPoolClaim{}).Where("pool_id IN ?", poolIDs).Order("id desc").Find(&claims).Error; err != nil {
				return nil, err
			}
			seen := make(map[int]bool, len(claims))
			for _, c := range claims {
				if seen[c.UserId] {
					continue
				}
				seen[c.UserId] = true
				scopedUserIDs = append(scopedUserIDs, c.UserId)
				uname := c.Username
				if uname == "" {
					uname = fmt.Sprintf("#%d", c.UserId)
				}
				result.UserOptions = append(result.UserOptions, AnalyticsUserOption{
					UserId:   c.UserId,
					Username: uname,
				})
			}
		}
		if filterUserID > 0 {
			if !slices.Contains(scopedUserIDs, filterUserID) {
				return result, nil
			}
			scopedUserIDs = []int{filterUserID}
		}
		if len(scopedUserIDs) == 0 {
			return result, nil
		}
	} else {
		// Admin viewing all pools: provide user dropdown from users table (capped to 200)
		var users []User
		if err := DB.Model(&User{}).Select("id, username").Order("id desc").Limit(200).Find(&users).Error; err != nil {
			return nil, err
		}
		for _, u := range users {
			result.UserOptions = append(result.UserOptions, AnalyticsUserOption{
				UserId:   u.Id,
				Username: u.Username,
			})
		}
		if filterUserID > 0 {
			needUserScope = true
			scopedUserIDs = []int{filterUserID}
		}
	}

	logDB := LOG_DB
	if logDB == nil {
		logDB = DB
	}
	baseQ := logDB.Model(&Log{}).Where("type IN ?", []int{LogTypeConsume, LogTypeError})
	if startTS > 0 {
		baseQ = baseQ.Where("created_at >= ?", startTS)
	}
	if endTS > 0 {
		baseQ = baseQ.Where("created_at <= ?", endTS)
	}
	if needUserScope {
		baseQ = baseQ.Where("user_id IN ?", scopedUserIDs)
	}

	type consumeAgg struct {
		PromptTokens     int64
		CompletionTokens int64
		ConsumedQuota    int64
		SuccessRequests  int64
	}
	var ca consumeAgg
	if err := baseQ.Session(&gorm.Session{}).
		Where("type = ?", LogTypeConsume).
		Select("COALESCE(SUM(prompt_tokens), 0) as prompt_tokens, COALESCE(SUM(completion_tokens), 0) as completion_tokens, COALESCE(SUM(quota), 0) as consumed_quota, COUNT(*) as success_requests").
		Scan(&ca).Error; err != nil {
		return nil, err
	}

	var errCnt int64
	if err := baseQ.Session(&gorm.Session{}).
		Where("type = ?", LogTypeError).
		Count(&errCnt).Error; err != nil {
		return nil, err
	}

	var activeUsers int64
	if err := baseQ.Session(&gorm.Session{}).
		Distinct("user_id").
		Count(&activeUsers).Error; err != nil {
		return nil, err
	}

	result.PromptTokens = ca.PromptTokens
	result.CompletionTokens = ca.CompletionTokens
	result.TotalTokens = ca.PromptTokens + ca.CompletionTokens
	result.ConsumedQuota = ca.ConsumedQuota
	result.SuccessRequests = ca.SuccessRequests
	result.ErrorRequests = errCnt
	result.TotalRequests = ca.SuccessRequests + errCnt
	result.ActiveUsers = activeUsers
	return result, nil
}

// AutoCloseExpiredPointPools closes up to limit pools whose end time has passed
// and that opted into auto-close, refunding any unspent budget to teacher-funded
// creators. Each pool is handled in its own transaction; a per-pool failure is
// logged and does not block the rest. Returns the number of pools actually closed.
func AutoCloseExpiredPointPools(limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	now := common.GetTimestamp()
	var due []PointPool
	if err := DB.Model(&PointPool{}).
		Where("auto_close_on_expiry = ? AND expires_at > 0 AND expires_at <= ? AND status IN ?",
			1, now, []int{PointPoolStatusActive, PointPoolStatusPaused}).
		Order("id").Limit(limit).Find(&due).Error; err != nil {
		return 0, err
	}
	closed := 0
	for i := range due {
		poolID := due[i].Id
		refunded := 0
		creatorID := 0
		poolName := ""
		didClose := false
		var reclaimEntries []poolReclaimEntry
		err := DB.Transaction(func(tx *gorm.DB) error {
			pool := &PointPool{}
			if err := lockForUpdate(tx).Where("id = ?", poolID).First(pool).Error; err != nil {
				return err
			}
			nowTs := common.GetTimestamp()
			if pool.AutoCloseOnExpiry != 1 || pool.ExpiresAt <= 0 || pool.ExpiresAt > nowTs {
				return nil
			}
			if pool.Status != PointPoolStatusActive && pool.Status != PointPoolStatusPaused {
				return nil
			}
			res := tx.Model(&PointPool{}).
				Where("id = ? AND status = ?", pool.Id, pool.Status).
				Updates(map[string]any{
					"status":       PointPoolStatusClosed,
					"updated_time": nowTs,
				})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return nil
			}
			didClose = true
			if pool.CreatorRole < common.RoleAdminUser {
				reclaimed := 0
				if pool.ReclaimClaimedOnClose == 1 {
					r, ents, rErr := reclaimClaimedUnusedWithinTx(tx, pool.Id)
					if rErr != nil {
						return rErr
					}
					reclaimed = r
					reclaimEntries = ents
				}
				back := (pool.TotalBudget - pool.UsedBudget) + reclaimed
				if back > 0 {
					if err := creditTopUpQuota(tx, pool.CreatorId, back, nil); err != nil {
						return err
					}
					refunded = back
					creatorID = pool.CreatorId
					poolName = pool.Name
				}
			}
			return nil
		})
		if err != nil {
			common.SysLog(common.LogText("failed to auto-close expired point pool %d: %s", poolID, err.Error()))
			continue
		}
		if didClose {
			closed++
		}
		if refunded > 0 {
			syncCreditUserQuotaCache(creatorID, refunded, common.LogText("point pool auto-close refund"))
			RecordLog(creatorID, LogTypeTopup, common.NewMessage(
				"Auto-refunded {{quota}} unused budget when point pool {{name}} ended",
				map[string]any{"quota": logger.FormatQuota(refunded), "name": poolName},
			))
		}
		for _, e := range reclaimEntries {
			if cErr := cacheDecrUserQuota(e.userID, int64(e.amount)); cErr != nil {
				common.SysLog(common.LogText("failed to sync point pool reclaim debit to user quota cache: %s", cErr.Error()))
			}
			RecordLog(e.userID, LogTypeManage, common.NewMessage(
				"Returned {{quota}} unused budget to the teacher when point pool {{name}} ended",
				map[string]any{"quota": logger.FormatQuota(e.amount), "name": poolName},
			))
		}
	}
	return closed, nil
}
