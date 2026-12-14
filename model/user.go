package model

import (
	"errors"
	"go-file/common"
	"strings"
	"time"

	"github.com/jinzhu/gorm"
	_ "github.com/jinzhu/gorm/dialects/sqlite"
)

type User struct {
	Id             int    `json:"id"`
	Username       string `json:"username" gorm:"unique;"`
	Password       string `json:"password" gorm:"not null;"`
	DisplayName    string `json:"displayName"`
	Role           int    `json:"role" gorm:"type:int;default:1"`   // 1=common, 5=vip, 10=admin
	Status         int    `json:"status" gorm:"type:int;default:1"` // 1=enabled, 2=disabled
	Token          string `json:"token"`
	VipExpireAt    int64  `json:"vipExpireAt" gorm:"default:0"` // Unix seconds; 0 means permanent if Role==RoleVipUser
	InviteCode     string `json:"inviteCode" gorm:"index"`
	InvitedBy      int    `json:"invitedBy" gorm:"index;default:0"`
	InvitedByName  string `json:"invitedByName"`
	UsedInviteCode string `json:"usedInviteCode"`
	InviteCount    int    `json:"inviteCount" gorm:"default:0"`
	CreatedAt      int64  `json:"createdAt" gorm:"default:0"`
	LastLoginAt    int64  `json:"lastLoginAt" gorm:"default:0"`
	Remark         string `json:"remark"`
}

type MemberStats struct {
	Total      int `json:"total"`
	ActiveVip  int `json:"activeVip"`
	ExpiredVip int `json:"expiredVip"`
	Admin      int `json:"admin"`
	Disabled   int `json:"disabled"`
	Invited    int `json:"invited"`
}

func (user *User) IsVipActive(now time.Time) bool {
	if user == nil || user.Role != common.RoleVipUser {
		return false
	}
	return user.VipExpireAt == 0 || user.VipExpireAt > now.Unix()
}

func (user *User) IsVipExpired(now time.Time) bool {
	if user == nil || user.Role != common.RoleVipUser {
		return false
	}
	return user.VipExpireAt > 0 && user.VipExpireAt <= now.Unix()
}

// EffectiveRole returns the user's currently active permission level,
// downgrading expired VIPs to common user without mutating the stored record.
func (user *User) EffectiveRole(now time.Time) int {
	if user == nil {
		return common.RoleGuestUser
	}
	if user.Role == common.RoleVipUser && !user.IsVipActive(now) {
		return common.RoleCommonUser
	}
	return user.Role
}

func (user *User) Insert() error {
	if user.CreatedAt == 0 {
		user.CreatedAt = time.Now().Unix()
	}
	if user.Status == 0 {
		user.Status = common.UserStatusEnabled
	}
	if user.Role == 0 {
		user.Role = common.RoleCommonUser
	}
	if user.DisplayName == "" {
		user.DisplayName = user.Username
	}
	if user.InviteCode == "" {
		code, err := GenerateUniqueCode(DB, 8)
		if err != nil {
			return err
		}
		user.InviteCode = code
	}
	if user.Password != "" && !common.IsPasswordHashed(user.Password) {
		hashed, err := common.HashPassword(user.Password)
		if err != nil {
			return err
		}
		user.Password = hashed
	}
	return DB.Create(user).Error
}

func (user *User) Update() error {
	return DB.Model(user).Updates(user).Error
}

func (user *User) UpdateFields(fields map[string]interface{}) error {
	return DB.Model(user).Updates(fields).Error
}

func (user *User) Delete() error {
	return DB.Delete(user).Error
}

func (user *User) EnsureInviteCode() error {
	if user == nil || user.Id == 0 {
		return nil
	}
	if user.InviteCode != "" {
		return nil
	}
	code, err := GenerateUniqueCode(DB, 8)
	if err != nil {
		return err
	}
	if err := DB.Model(user).Update("invite_code", code).Error; err != nil {
		return err
	}
	user.InviteCode = code
	return nil
}

func (user *User) ResetInviteCode() (string, error) {
	if user == nil || user.Id == 0 {
		return "", errors.New("用户不存在")
	}
	code, err := GenerateUniqueCode(DB, 8)
	if err != nil {
		return "", err
	}
	if err := DB.Model(user).Update("invite_code", code).Error; err != nil {
		return "", err
	}
	user.InviteCode = code
	return code, nil
}

func (user *User) ValidateAndFill() {
	if user.Username == "" || user.Password == "" {
		user.Status = 0
		return
	}
	matched, err := AuthenticateUser(user.Username, user.Password)
	if err != nil || matched == nil {
		user.Id = 0
		user.Status = 0
		return
	}
	*user = *matched
}

// AuthenticateUser verifies username & password (supporting bcrypt and legacy plaintext),
// upgrades legacy plaintext hashes transparently, and records last login time.
func AuthenticateUser(username, password string) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, errors.New("用户名或密码不能为空")
	}
	var user User
	if err := DB.Where("username = ?", username).First(&user).Error; err != nil {
		return nil, errors.New("用户名或密码错误")
	}
	if user.Status != common.UserStatusEnabled {
		return nil, errors.New("该账号已被封禁")
	}
	matched, needsUpgrade := common.VerifyPassword(user.Password, password)
	if !matched {
		return nil, errors.New("用户名或密码错误")
	}

	updates := map[string]interface{}{
		"last_login_at": time.Now().Unix(),
	}
	if needsUpgrade {
		if hashed, err := common.HashPassword(password); err == nil {
			updates["password"] = hashed
			user.Password = hashed
		}
	}
	if user.InviteCode == "" {
		if code, err := GenerateUniqueCode(DB, 8); err == nil {
			updates["invite_code"] = code
			user.InviteCode = code
		}
	}
	_ = DB.Model(&user).Updates(updates).Error
	user.LastLoginAt = updates["last_login_at"].(int64)
	return &user, nil
}

func GetUserById(id int) (*User, error) {
	if id <= 0 || DB == nil {
		return nil, gorm.ErrRecordNotFound
	}
	var user User
	if err := DB.Where("id = ?", id).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func GetUserByUsername(username string) (*User, error) {
	username = strings.TrimSpace(username)
	if username == "" || DB == nil {
		return nil, gorm.ErrRecordNotFound
	}
	var user User
	if err := DB.Where("username = ?", username).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func GetUserByInviteCode(code string) (*User, error) {
	code = common.NormalizeInviteCode(code)
	if code == "" || DB == nil {
		return nil, gorm.ErrRecordNotFound
	}
	var user User
	if err := DB.Where("invite_code = ?", code).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func ValidateUserToken(token string) (user *User) {
	if token == "" || DB == nil {
		return nil
	}
	token = strings.TrimSpace(strings.Replace(token, "Bearer ", "", 1))
	if token == "" {
		return nil
	}
	user = &User{}
	if DB.Where("token = ? AND status = ?", token, common.UserStatusEnabled).First(user).RowsAffected == 1 {
		return user
	}
	return nil
}

func CountEnabledAdmins(excludeId int) int {
	var count int
	q := DB.Model(&User{}).Where("role = ? AND status = ?", common.RoleAdminUser, common.UserStatusEnabled)
	if excludeId > 0 {
		q = q.Where("id != ?", excludeId)
	}
	q.Count(&count)
	return count
}

func GetMemberStats(now time.Time) MemberStats {
	var stats MemberStats
	if DB == nil {
		return stats
	}
	nowUnix := now.Unix()
	DB.Model(&User{}).Count(&stats.Total)
	DB.Model(&User{}).Where("role = ?", common.RoleAdminUser).Count(&stats.Admin)
	DB.Model(&User{}).Where("role = ? AND (vip_expire_at = 0 OR vip_expire_at > ?)", common.RoleVipUser, nowUnix).Count(&stats.ActiveVip)
	DB.Model(&User{}).Where("role = ? AND vip_expire_at > 0 AND vip_expire_at <= ?", common.RoleVipUser, nowUnix).Count(&stats.ExpiredVip)
	DB.Model(&User{}).Where("status = ?", common.UserStatusDisabled).Count(&stats.Disabled)
	DB.Model(&User{}).Where("used_invite_code != ''").Count(&stats.Invited)
	return stats
}

func ListMembers(keyword string, roleFilter string, statusFilter int, page, pageSize int, now time.Time) ([]*User, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := DB.Model(&User{})
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("username LIKE ? OR display_name LIKE ? OR invite_code LIKE ? OR invited_by_name LIKE ? OR remark LIKE ?",
			like, like, like, like, like)
	}
	nowUnix := now.Unix()
	switch roleFilter {
	case "admin":
		q = q.Where("role = ?", common.RoleAdminUser)
	case "vip":
		q = q.Where("role = ? AND (vip_expire_at = 0 OR vip_expire_at > ?)", common.RoleVipUser, nowUnix)
	case "vip_expired":
		q = q.Where("role = ? AND vip_expire_at > 0 AND vip_expire_at <= ?", common.RoleVipUser, nowUnix)
	case "common":
		q = q.Where("role = ?", common.RoleCommonUser)
	}
	if statusFilter == common.UserStatusEnabled || statusFilter == common.UserStatusDisabled {
		q = q.Where("status = ?", statusFilter)
	}

	var total int
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []*User
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&users).Error; err != nil {
		return nil, 0, err
	}
	return users, total, nil
}

func ensureUserInviteCodes() {
	var users []*User
	DB.Where("invite_code = '' OR invite_code IS NULL").Find(&users)
	for _, u := range users {
		_ = u.EnsureInviteCode()
	}
}
