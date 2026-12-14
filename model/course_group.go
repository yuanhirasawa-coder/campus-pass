package model

import (
	"crypto/rand"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

// A CourseGroup is a self-service cohort for one course. Students join by
// entering the course's join code (announced in class); no roster has to be
// maintained. Point pools bound to a course can only be claimed by members.
const (
	CourseGroupStatusActive   = 1
	CourseGroupStatusArchived = 2
)

var (
	ErrCourseGroupNotFound  = errors.New("course not found")
	ErrCourseGroupInvalid   = errors.New("invalid course parameters")
	ErrCourseGroupForbidden = errors.New("not allowed to use this course")
	ErrPointPoolNotMember   = errors.New("this point pool is limited to course members")
)

type CourseGroup struct {
	Id          int    `json:"id" gorm:"primaryKey"`
	TeacherId   int    `json:"teacher_id" gorm:"index;not null"`
	TeacherName string `json:"teacher_name" gorm:"type:varchar(128)"`
	Name        string `json:"name" gorm:"type:varchar(128);not null"`
	JoinCode    string `json:"join_code" gorm:"type:varchar(32);uniqueIndex;not null"`
	Status      int    `json:"status" gorm:"index;not null;default:1"`
	CreatedTime int64  `json:"created_time" gorm:"bigint;not null"`
	UpdatedTime int64  `json:"updated_time" gorm:"bigint;not null"`
	MemberCount int64  `json:"member_count" gorm:"-:all"`
}

type CourseGroupMember struct {
	Id         int    `json:"id" gorm:"primaryKey"`
	GroupId    int    `json:"group_id" gorm:"uniqueIndex:idx_course_member;index;not null"`
	UserId     int    `json:"user_id" gorm:"uniqueIndex:idx_course_member;index;not null"`
	Username   string `json:"username" gorm:"type:varchar(128)"`
	JoinedTime int64  `json:"joined_time" gorm:"bigint;not null"`
}

// CoursePoolView is what a member sees for one open pool in their course.
type CoursePoolView struct {
	Id              int    `json:"id"`
	Name            string `json:"name"`
	ClaimCode       string `json:"claim_code"`
	PerUserQuota    int    `json:"per_user_quota"`
	RemainingBudget int    `json:"remaining_budget"`
	ExpiresAt       int64  `json:"expires_at"`
	InWindow        bool   `json:"in_window"`
	AlreadyClaimed  bool   `json:"already_claimed"`
	Claimable       bool   `json:"claimable"`
}

type JoinedCourseView struct {
	Id          int               `json:"id"`
	Name        string            `json:"name"`
	TeacherName string            `json:"teacher_name"`
	JoinedTime  int64             `json:"joined_time"`
	Pools       []*CoursePoolView `json:"pools"`
}

// Unambiguous alphabet (no 0/O/1/I/L) so codes are easy to read aloud in class.
const courseCodeAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func generateCourseJoinCode() (string, error) {
	var sb strings.Builder
	sb.WriteString("class-")
	max := big.NewInt(int64(len(courseCodeAlphabet)))
	for i := 0; i < 6; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		sb.WriteByte(courseCodeAlphabet[n.Int64()])
	}
	return sb.String(), nil
}

func NormalizeCourseJoinCode(code string) string {
	return strings.ToLower(strings.TrimSpace(code))
}

func CreateCourseGroup(teacherID int, teacherName string, name string) (*CourseGroup, error) {
	name = strings.TrimSpace(name)
	if teacherID <= 0 || name == "" || len([]rune(name)) > 64 {
		return nil, ErrCourseGroupInvalid
	}
	now := common.GetTimestamp()
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		code, err := generateCourseJoinCode()
		if err != nil {
			return nil, err
		}
		group := &CourseGroup{
			TeacherId:   teacherID,
			TeacherName: teacherName,
			Name:        name,
			JoinCode:    code,
			Status:      CourseGroupStatusActive,
			CreatedTime: now,
			UpdatedTime: now,
		}
		if err := DB.Create(group).Error; err != nil {
			lastErr = err
			continue // most likely a join-code collision; retry with a new code
		}
		return group, nil
	}
	return nil, lastErr
}

func ListCourseGroupsByTeacher(teacherID int, includeAll bool) ([]*CourseGroup, error) {
	var groups []*CourseGroup
	query := DB.Model(&CourseGroup{}).Where("status = ?", CourseGroupStatusActive).Order("id desc")
	if !includeAll {
		query = query.Where("teacher_id = ?", teacherID)
	}
	if err := query.Find(&groups).Error; err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return groups, nil
	}
	ids := make([]int, 0, len(groups))
	for _, g := range groups {
		ids = append(ids, g.Id)
	}
	type countRow struct {
		GroupId int
		Cnt     int64
	}
	var rows []countRow
	if err := DB.Model(&CourseGroupMember{}).Select("group_id, count(*) as cnt").
		Where("group_id IN ?", ids).Group("group_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	counts := make(map[int]int64, len(rows))
	for _, r := range rows {
		counts[r.GroupId] = r.Cnt
	}
	for _, g := range groups {
		g.MemberCount = counts[g.Id]
	}
	return groups, nil
}

func GetCourseGroupByID(id int) (*CourseGroup, error) {
	var g CourseGroup
	if err := DB.Where("id = ?", id).First(&g).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCourseGroupNotFound
		}
		return nil, err
	}
	return &g, nil
}

// CanBindCourseGroup reports whether a pool creator may bind a pool to the course.
func CanBindCourseGroup(groupID int, actorID int, actorRole int) error {
	if groupID == 0 {
		return nil
	}
	g, err := GetCourseGroupByID(groupID)
	if err != nil {
		return err
	}
	if g.Status != CourseGroupStatusActive {
		return ErrCourseGroupNotFound
	}
	if g.TeacherId != actorID && actorRole < common.RoleAdminUser {
		return ErrCourseGroupForbidden
	}
	return nil
}

// JoinCourseGroupByCode adds the user to the course. Joining twice is a no-op.
func JoinCourseGroupByCode(code string, userID int, username string) (*CourseGroup, bool, error) {
	code = NormalizeCourseJoinCode(code)
	if code == "" || userID <= 0 {
		return nil, false, ErrCourseGroupNotFound
	}
	var g CourseGroup
	if err := DB.Where("join_code = ? AND status = ?", code, CourseGroupStatusActive).First(&g).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, false, ErrCourseGroupNotFound
		}
		return nil, false, err
	}
	var existing int64
	if err := DB.Model(&CourseGroupMember{}).Where("group_id = ? AND user_id = ?", g.Id, userID).Count(&existing).Error; err != nil {
		return nil, false, err
	}
	if existing > 0 {
		return &g, true, nil
	}
	member := &CourseGroupMember{GroupId: g.Id, UserId: userID, Username: username, JoinedTime: common.GetTimestamp()}
	if err := DB.Create(member).Error; err != nil {
		// A concurrent duplicate join hits the unique index; treat as already joined.
		var again int64
		if cErr := DB.Model(&CourseGroupMember{}).Where("group_id = ? AND user_id = ?", g.Id, userID).Count(&again).Error; cErr == nil && again > 0 {
			return &g, true, nil
		}
		return nil, false, err
	}
	return &g, false, nil
}

func isCourseGroupMember(tx *gorm.DB, groupID int, userID int) (bool, error) {
	var cnt int64
	if err := tx.Model(&CourseGroupMember{}).Where("group_id = ? AND user_id = ?", groupID, userID).Count(&cnt).Error; err != nil {
		return false, err
	}
	return cnt > 0, nil
}

// CanUserAccessPointPool enforces the course boundary: a pool bound to a course
// is visible/claimable only to that course's members (and its own creator).
func CanUserAccessPointPool(pool *PointPool, userID int) (bool, error) {
	if pool == nil || pool.CourseGroupId == 0 || pool.CreatorId == userID {
		return true, nil
	}
	return isCourseGroupMember(DB, pool.CourseGroupId, userID)
}

// ListJoinedCoursesWithPools returns the user's courses and each course's
// currently open (active, unexpired) pools.
func ListJoinedCoursesWithPools(userID int, nowTime time.Time) ([]*JoinedCourseView, error) {
	var members []CourseGroupMember
	if err := DB.Where("user_id = ?", userID).Order("joined_time desc").Find(&members).Error; err != nil {
		return nil, err
	}
	result := make([]*JoinedCourseView, 0, len(members))
	if len(members) == 0 {
		return result, nil
	}
	groupIDs := make([]int, 0, len(members))
	joinedAt := make(map[int]int64, len(members))
	for _, m := range members {
		groupIDs = append(groupIDs, m.GroupId)
		joinedAt[m.GroupId] = m.JoinedTime
	}
	var groups []CourseGroup
	if err := DB.Where("id IN ? AND status = ?", groupIDs, CourseGroupStatusActive).Find(&groups).Error; err != nil {
		return nil, err
	}
	nowTs := nowTime.Unix()
	var pools []PointPool
	if err := DB.Where("course_group_id IN ? AND status = ? AND (expires_at = 0 OR expires_at > ?)",
		groupIDs, PointPoolStatusActive, nowTs).Order("id desc").Find(&pools).Error; err != nil {
		return nil, err
	}
	claimed := map[int]bool{}
	if len(pools) > 0 {
		poolIDs := make([]int, 0, len(pools))
		for _, p := range pools {
			poolIDs = append(poolIDs, p.Id)
		}
		var claimRows []PointPoolClaim
		if err := DB.Where("user_id = ? AND pool_id IN ?", userID, poolIDs).Find(&claimRows).Error; err != nil {
			return nil, err
		}
		for _, c := range claimRows {
			claimed[c.PoolId] = true
		}
	}
	poolsByGroup := map[int][]*CoursePoolView{}
	for i := range pools {
		p := &pools[i]
		remaining := max(0, p.TotalBudget-p.UsedBudget)
		inWindow := p.IsClaimWindowOpen(nowTime)
		already := claimed[p.Id]
		poolsByGroup[p.CourseGroupId] = append(poolsByGroup[p.CourseGroupId], &CoursePoolView{
			Id:              p.Id,
			Name:            p.Name,
			ClaimCode:       p.ClaimCode,
			PerUserQuota:    p.PerUserQuota,
			RemainingBudget: remaining,
			ExpiresAt:       p.ExpiresAt,
			InWindow:        inWindow,
			AlreadyClaimed:  already,
			Claimable:       inWindow && !already && remaining >= p.PerUserQuota,
		})
	}
	groupByID := make(map[int]CourseGroup, len(groups))
	for _, g := range groups {
		groupByID[g.Id] = g
	}
	for _, m := range members {
		g, ok := groupByID[m.GroupId]
		if !ok {
			continue
		}
		pv := poolsByGroup[g.Id]
		if pv == nil {
			pv = []*CoursePoolView{}
		}
		result = append(result, &JoinedCourseView{
			Id:          g.Id,
			Name:        g.Name,
			TeacherName: g.TeacherName,
			JoinedTime:  joinedAt[g.Id],
			Pools:       pv,
		})
	}
	return result, nil
}
