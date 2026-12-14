package model

import (
	"errors"
	"go-file/common"
	"strings"
	"time"

	"github.com/jinzhu/gorm"
)

const (
	InviteCodeStatusEnabled  = 1
	InviteCodeStatusDisabled = 2

	InviteTypeAdmin = "admin_code"
	InviteTypeUser  = "user_invite"
)

type InviteCode struct {
	Id          int    `json:"id"`
	Code        string `json:"code" gorm:"unique;not null"`
	CreatorId   int    `json:"creatorId" gorm:"index"`
	CreatorName string `json:"creatorName"`
	MaxUses     int    `json:"maxUses" gorm:"default:1"`   // 0 = unlimited
	UsedCount   int    `json:"usedCount" gorm:"default:0"`
	Role        int    `json:"role" gorm:"default:1"`      // 1=common, 5=vip
	VipDays     int    `json:"vipDays" gorm:"default:0"`   // when Role==5: 0=permanent, >0=N days
	ExpiresAt   int64  `json:"expiresAt" gorm:"default:0"` // Unix seconds; 0=never expires
	Status      int    `json:"status" gorm:"default:1"`    // 1=enabled, 2=disabled
	Remark      string `json:"remark"`
	CreatedAt   int64  `json:"createdAt" gorm:"default:0"`
	LastUsedAt  int64  `json:"lastUsedAt" gorm:"default:0"`
}

type InviteRecord struct {
	Id             int    `json:"id"`
	Code           string `json:"code" gorm:"index"`
	CodeType       string `json:"codeType"` // admin_code | user_invite
	InviterId      int    `json:"inviterId" gorm:"index"`
	InviterName    string `json:"inviterName"`
	InviteeId      int    `json:"inviteeId" gorm:"index"`
	InviteeName    string `json:"inviteeName"`
	GrantedRole    int    `json:"grantedRole"`
	GrantedVipDays int    `json:"grantedVipDays"`
	CreatedAt      int64  `json:"createdAt"`
}

type InviteCheckResult struct {
	Valid       bool   `json:"valid"`
	Code        string `json:"code"`
	CodeType    string `json:"codeType"`
	InviterName string `json:"inviterName"`
	Role        int    `json:"role"`
	VipDays     int    `json:"vipDays"`
	Message     string `json:"message"`
}

func (ic *InviteCode) IsExpired(now time.Time) bool {
	return ic.ExpiresAt > 0 && now.Unix() > ic.ExpiresAt
}

func (ic *InviteCode) IsExhausted() bool {
	return ic.MaxUses > 0 && ic.UsedCount >= ic.MaxUses
}

func (ic *InviteCode) StateLabel(now time.Time) string {
	if ic.Status != InviteCodeStatusEnabled {
		return "disabled"
	}
	if ic.IsExpired(now) {
		return "expired"
	}
	if ic.IsExhausted() {
		return "exhausted"
	}
	return "active"
}

// GenerateUniqueCode generates a random invite code guaranteed not to exist in either invite_codes or users.
func GenerateUniqueCode(db *gorm.DB, length int) (string, error) {
	for i := 0; i < 20; i++ {
		code, err := common.GenerateRandomCode(length)
		if err != nil {
			return "", err
		}
		if !isCodeTaken(db, code) {
			return code, nil
		}
	}
	return "", errors.New("无法生成唯一邀请码，请重试")
}

func isCodeTaken(db *gorm.DB, code string) bool {
	var count int
	db.Model(&InviteCode{}).Where("code = ?", code).Count(&count)
	if count > 0 {
		return true
	}
	db.Model(&User{}).Where("invite_code = ?", code).Count(&count)
	return count > 0
}

type CreateInviteCodesParams struct {
	CreatorId   int
	CreatorName string
	Count       int
	CustomCode  string
	MaxUses     int
	Role        int
	VipDays     int
	ExpiresAt   int64
	Remark      string
}

func CreateInviteCodes(params CreateInviteCodesParams) ([]*InviteCode, error) {
	if params.Count <= 0 {
		params.Count = 1
	}
	if params.Count > 50 {
		return nil, errors.New("单次最多生成 50 个邀请码")
	}
	if params.MaxUses < 0 {
		return nil, errors.New("可用次数不能为负数")
	}
	if params.Role != common.RoleCommonUser && params.Role != common.RoleVipUser {
		return nil, errors.New("邀请码仅支持赋予普通用户或 VIP 会员角色")
	}
	if params.Role == common.RoleCommonUser {
		params.VipDays = 0
	} else if params.VipDays < 0 {
		return nil, errors.New("VIP 天数不能为负数")
	}

	custom := common.NormalizeInviteCode(params.CustomCode)
	if custom != "" {
		if params.Count > 1 {
			return nil, errors.New("使用自定义邀请码时，生成数量必须为 1")
		}
		if err := common.ValidateCustomInviteCode(custom); err != nil {
			return nil, err
		}
	}

	now := time.Now().Unix()
	tx := DB.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}

	created := make([]*InviteCode, 0, params.Count)
	for i := 0; i < params.Count; i++ {
		code := custom
		if code == "" {
			var err error
			code, err = GenerateUniqueCode(tx, 8)
			if err != nil {
				tx.Rollback()
				return nil, err
			}
		} else if isCodeTaken(tx, code) {
			tx.Rollback()
			return nil, errors.New("该邀请码已存在，请换一个")
		}

		item := &InviteCode{
			Code:        code,
			CreatorId:   params.CreatorId,
			CreatorName: params.CreatorName,
			MaxUses:     params.MaxUses,
			UsedCount:   0,
			Role:        params.Role,
			VipDays:     params.VipDays,
			ExpiresAt:   params.ExpiresAt,
			Status:      InviteCodeStatusEnabled,
			Remark:      strings.TrimSpace(params.Remark),
			CreatedAt:   now,
		}
		if err := tx.Create(item).Error; err != nil {
			tx.Rollback()
			return nil, err
		}
		created = append(created, item)
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return created, nil
}

func ListInviteCodes(keyword string, stateFilter string, page, pageSize int, now time.Time) ([]*InviteCode, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := DB.Model(&InviteCode{})
	keyword = strings.TrimSpace(keyword)
	if keyword != "" {
		like := "%" + keyword + "%"
		q = q.Where("code LIKE ? OR remark LIKE ? OR creator_name LIKE ?", like, like, like)
	}
	nowUnix := now.Unix()
	switch stateFilter {
	case "active":
		q = q.Where("status = ? AND (expires_at = 0 OR expires_at > ?) AND (max_uses = 0 OR used_count < max_uses)",
			InviteCodeStatusEnabled, nowUnix)
	case "exhausted":
		q = q.Where("status = ? AND max_uses > 0 AND used_count >= max_uses", InviteCodeStatusEnabled)
	case "expired":
		q = q.Where("status = ? AND expires_at > 0 AND expires_at <= ?", InviteCodeStatusEnabled, nowUnix)
	case "disabled":
		q = q.Where("status = ?", InviteCodeStatusDisabled)
	}

	var total int
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []*InviteCode
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func GetInviteCodeById(id int) (*InviteCode, error) {
	var item InviteCode
	if err := DB.Where("id = ?", id).First(&item).Error; err != nil {
		return nil, err
	}
	return &item, nil
}

func ListInviteRecords(code string, inviterId int, page, pageSize int) ([]*InviteRecord, int, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	q := DB.Model(&InviteRecord{})
	code = common.NormalizeInviteCode(code)
	if code != "" {
		q = q.Where("code = ?", code)
	}
	if inviterId > 0 {
		q = q.Where("inviter_id = ?", inviterId)
	}
	var total int
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var records []*InviteRecord
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&records).Error; err != nil {
		return nil, 0, err
	}
	return records, total, nil
}

// CheckInviteCode validates an admin invite code or a user's personal invite code without consuming it.
func CheckInviteCode(rawCode string, now time.Time) InviteCheckResult {
	code := common.NormalizeInviteCode(rawCode)
	if code == "" {
		return InviteCheckResult{Valid: false, Message: "请输入邀请码"}
	}

	var ic InviteCode
	if err := DB.Where("code = ?", code).First(&ic).Error; err == nil {
		if ic.Status != InviteCodeStatusEnabled {
			return InviteCheckResult{Valid: false, Code: code, Message: "该邀请码已被禁用"}
		}
		if ic.IsExpired(now) {
			return InviteCheckResult{Valid: false, Code: code, Message: "该邀请码已过期"}
		}
		if ic.IsExhausted() {
			return InviteCheckResult{Valid: false, Code: code, Message: "该邀请码已达到使用次数上限"}
		}
		return InviteCheckResult{
			Valid:       true,
			Code:        ic.Code,
			CodeType:    InviteTypeAdmin,
			InviterName: ic.CreatorName,
			Role:        ic.Role,
			VipDays:     ic.VipDays,
		}
	}

	var inviter User
	if err := DB.Where("invite_code = ?", code).First(&inviter).Error; err == nil {
		if !common.AllowUserInvite {
			return InviteCheckResult{Valid: false, Code: code, Message: "当前未开放用户个人邀请，请使用管理员邀请码"}
		}
		if inviter.Status != common.UserStatusEnabled {
			return InviteCheckResult{Valid: false, Code: code, Message: "该邀请链接已失效"}
		}
		inviterLabel := inviter.DisplayName
		if inviterLabel == "" {
			inviterLabel = inviter.Username
		}
		return InviteCheckResult{
			Valid:       true,
			Code:        inviter.InviteCode,
			CodeType:    InviteTypeUser,
			InviterName: inviterLabel,
			Role:        common.RoleCommonUser,
		}
	}

	return InviteCheckResult{Valid: false, Code: code, Message: "邀请码无效或不存在"}
}

type RegisterParams struct {
	Username    string
	Password    string
	DisplayName string
	InviteCode  string
}

// RegisterUserWithInvite performs registration atomically within a transaction,
// honoring RegisterMode and AllowUserInvite and preventing race conditions on invite codes.
func RegisterUserWithInvite(params RegisterParams, now time.Time) (*User, error) {
	if common.RegisterMode == common.RegisterModeClosed {
		return nil, errors.New("系统当前已关闭用户注册")
	}
	username := strings.TrimSpace(params.Username)
	if err := common.ValidateUsername(username); err != nil {
		return nil, err
	}
	if len(params.Password) < 6 {
		return nil, errors.New("密码长度不能少于 6 位")
	}
	if len(params.Password) > 72 {
		return nil, errors.New("密码长度不能超过 72 位")
	}
	displayName := strings.TrimSpace(params.DisplayName)
	if displayName == "" {
		displayName = username
	}
	if len([]rune(displayName)) > 32 {
		return nil, errors.New("显示名称不能超过 32 个字符")
	}

	code := common.NormalizeInviteCode(params.InviteCode)
	if common.RegisterMode == common.RegisterModeInvite && code == "" {
		return nil, errors.New("当前为邀请注册模式，请填写有效的邀请码")
	}

	hashedPassword, err := common.HashPassword(params.Password)
	if err != nil {
		return nil, err
	}

	tx := DB.Begin()
	if tx.Error != nil {
		return nil, tx.Error
	}

	var existing int
	tx.Model(&User{}).Where("username = ?", username).Count(&existing)
	if existing > 0 {
		tx.Rollback()
		return nil, errors.New("该用户名已被占用")
	}

	nowUnix := now.Unix()
	newUser := &User{
		Username:    username,
		Password:    hashedPassword,
		DisplayName: displayName,
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		CreatedAt:   nowUnix,
		LastLoginAt: nowUnix,
	}

	var record *InviteRecord
	if code != "" {
		var ic InviteCode
		if err := tx.Where("code = ?", code).First(&ic).Error; err == nil {
			if ic.Status != InviteCodeStatusEnabled {
				tx.Rollback()
				return nil, errors.New("该邀请码已被禁用")
			}
			if ic.IsExpired(now) {
				tx.Rollback()
				return nil, errors.New("该邀请码已过期")
			}
			if ic.IsExhausted() {
				tx.Rollback()
				return nil, errors.New("该邀请码已达到使用次数上限")
			}
			res := tx.Model(&InviteCode{}).
				Where("id = ? AND status = ? AND (max_uses = 0 OR used_count < max_uses) AND (expires_at = 0 OR expires_at > ?)",
					ic.Id, InviteCodeStatusEnabled, nowUnix).
				Updates(map[string]interface{}{
					"used_count":   gorm.Expr("used_count + 1"),
					"last_used_at": nowUnix,
				})
			if res.Error != nil {
				tx.Rollback()
				return nil, res.Error
			}
			if res.RowsAffected == 0 {
				tx.Rollback()
				return nil, errors.New("该邀请码已失效或已用完")
			}
			newUser.Role = ic.Role
			if ic.Role == common.RoleVipUser && ic.VipDays > 0 {
				newUser.VipExpireAt = now.AddDate(0, 0, ic.VipDays).Unix()
			}
			newUser.InvitedBy = ic.CreatorId
			newUser.InvitedByName = ic.CreatorName
			newUser.UsedInviteCode = ic.Code
			record = &InviteRecord{
				Code:           ic.Code,
				CodeType:       InviteTypeAdmin,
				InviterId:      ic.CreatorId,
				InviterName:    ic.CreatorName,
				InviteeName:    username,
				GrantedRole:    ic.Role,
				GrantedVipDays: ic.VipDays,
				CreatedAt:      nowUnix,
			}
		} else {
			var inviter User
			if err := tx.Where("invite_code = ?", code).First(&inviter).Error; err != nil {
				tx.Rollback()
				return nil, errors.New("邀请码无效或不存在")
			}
			if !common.AllowUserInvite {
				tx.Rollback()
				return nil, errors.New("当前未开放用户个人邀请，请使用管理员邀请码")
			}
			if inviter.Status != common.UserStatusEnabled {
				tx.Rollback()
				return nil, errors.New("该邀请链接已失效")
			}
			if err := tx.Model(&User{}).Where("id = ?", inviter.Id).
				Update("invite_count", gorm.Expr("invite_count + 1")).Error; err != nil {
				tx.Rollback()
				return nil, err
			}
			newUser.InvitedBy = inviter.Id
			newUser.InvitedByName = inviter.Username
			newUser.UsedInviteCode = inviter.InviteCode
			record = &InviteRecord{
				Code:        inviter.InviteCode,
				CodeType:    InviteTypeUser,
				InviterId:   inviter.Id,
				InviterName: inviter.Username,
				InviteeName: username,
				GrantedRole: common.RoleCommonUser,
				CreatedAt:   nowUnix,
			}
		}
	}

	personalCode, err := GenerateUniqueCode(tx, 8)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	newUser.InviteCode = personalCode

	if err := tx.Create(newUser).Error; err != nil {
		tx.Rollback()
		return nil, err
	}

	if record != nil {
		record.InviteeId = newUser.Id
		if err := tx.Create(record).Error; err != nil {
			tx.Rollback()
			return nil, err
		}
	}

	if err := tx.Commit().Error; err != nil {
		return nil, err
	}
	return newUser, nil
}
