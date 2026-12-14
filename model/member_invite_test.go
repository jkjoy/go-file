package model

import (
	"go-file/common"
	"path/filepath"
	"testing"
	"time"

	"github.com/jinzhu/gorm"
)

func openMemberTestDB(t *testing.T) {
	t.Helper()
	db, err := gorm.Open("sqlite3", filepath.Join(t.TempDir(), "member.db"))
	if err == nil {
		err = db.DB().Ping()
	}
	if err != nil {
		t.Skipf("SQLite is unavailable (requires cgo): %v", err)
	}
	if err := db.AutoMigrate(&User{}, &InviteCode{}, &InviteRecord{}, &Option{}).Error; err != nil {
		t.Fatal(err)
	}
	prevDB := DB
	prevRegMode := common.RegisterMode
	prevAllowUserInvite := common.AllowUserInvite
	prevOptions := common.OptionMap

	DB = db
	common.RegisterMode = common.RegisterModeInvite
	common.AllowUserInvite = true
	InitOptionMap()

	t.Cleanup(func() {
		DB = prevDB
		common.RegisterMode = prevRegMode
		common.AllowUserInvite = prevAllowUserInvite
		common.OptionMap = prevOptions
		_ = db.Close()
	})
}

func TestLegacyPlaintextLoginUpgradesToBcrypt(t *testing.T) {
	openMemberTestDB(t)
	legacy := &User{
		Username:    "legacyadmin",
		Password:    "123456",
		DisplayName: "Legacy",
		Role:        common.RoleAdminUser,
		Status:      common.UserStatusEnabled,
	}
	if err := DB.Create(legacy).Error; err != nil {
		t.Fatal(err)
	}

	user, err := AuthenticateUser("legacyadmin", "123456")
	if err != nil {
		t.Fatalf("legacy login failed: %v", err)
	}
	if !common.IsPasswordHashed(user.Password) {
		t.Fatalf("expected password to upgrade to bcrypt, got %q", user.Password)
	}
	if user.InviteCode == "" {
		t.Fatal("expected invite code to be generated on login")
	}

	// Re-authenticate against upgraded hash
	if _, err := AuthenticateUser("legacyadmin", "123456"); err != nil {
		t.Fatalf("bcrypt login after upgrade failed: %v", err)
	}
	if _, err := AuthenticateUser("legacyadmin", "wrong"); err == nil {
		t.Fatal("wrong password should fail")
	}
}

func TestAdminInviteCodeAndVipRegistration(t *testing.T) {
	openMemberTestDB(t)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

	admin := &User{
		Username: "admin",
		Password: "password123",
		Role:     common.RoleAdminUser,
		Status:   common.UserStatusEnabled,
	}
	if err := admin.Insert(); err != nil {
		t.Fatal(err)
	}

	codes, err := CreateInviteCodes(CreateInviteCodesParams{
		CreatorId:   admin.Id,
		CreatorName: admin.Username,
		Count:       1,
		CustomCode:  "VIP30DAYS",
		MaxUses:     1,
		Role:        common.RoleVipUser,
		VipDays:     30,
		ExpiresAt:   now.Add(24 * time.Hour).Unix(),
		Remark:      "VIP promo",
	})
	if err != nil || len(codes) != 1 {
		t.Fatalf("CreateInviteCodes failed: %v", err)
	}

	// Check lowercase input matches normalized code
	check := CheckInviteCode("vip30days", now)
	if !check.Valid || check.CodeType != InviteTypeAdmin || check.Role != common.RoleVipUser || check.VipDays != 30 {
		t.Fatalf("unexpected check result: %+v", check)
	}

	// Register with the single-use VIP invite code
	vipUser, err := RegisterUserWithInvite(RegisterParams{
		Username:   "vip_alice",
		Password:   "pass123456",
		InviteCode: "vip30days",
	}, now)
	if err != nil {
		t.Fatalf("RegisterUserWithInvite failed: %v", err)
	}
	if vipUser.Role != common.RoleVipUser || !vipUser.IsVipActive(now) {
		t.Fatalf("expected active VIP user, got role=%d expire=%d", vipUser.Role, vipUser.VipExpireAt)
	}
	if vipUser.EffectiveRole(now) != common.RoleVipUser {
		t.Fatalf("expected EffectiveRole=RoleVipUser, got %d", vipUser.EffectiveRole(now))
	}
	// After 31 days, EffectiveRole must downgrade to common user
	after31Days := now.AddDate(0, 0, 31)
	if vipUser.IsVipActive(after31Days) || !vipUser.IsVipExpired(after31Days) {
		t.Fatal("VIP should be expired after 31 days")
	}
	if vipUser.EffectiveRole(after31Days) != common.RoleCommonUser {
		t.Fatalf("expected expired VIP EffectiveRole=RoleCommonUser, got %d", vipUser.EffectiveRole(after31Days))
	}

	// Second use of the single-use code must fail
	if _, err := RegisterUserWithInvite(RegisterParams{
		Username:   "vip_bob",
		Password:   "pass123456",
		InviteCode: "VIP30DAYS",
	}, now); err == nil {
		t.Fatal("exhausted invite code must be rejected")
	}

	// Verify invite record was created
	records, total, err := ListInviteRecords("VIP30DAYS", 0, 1, 10)
	if err != nil || total != 1 || len(records) != 1 {
		t.Fatalf("expected 1 invite record, got total=%d err=%v", total, err)
	}
	if records[0].InviteeName != "vip_alice" || records[0].GrantedRole != common.RoleVipUser || records[0].GrantedVipDays != 30 {
		t.Fatalf("unexpected invite record: %+v", records[0])
	}
}

func TestUserPersonalInviteAndRegisterModes(t *testing.T) {
	openMemberTestDB(t)
	now := time.Now()

	inviter := &User{
		Username: "inviter01",
		Password: "password123",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
	}
	if err := inviter.Insert(); err != nil {
		t.Fatal(err)
	}

	// Invite mode requires code
	common.RegisterMode = common.RegisterModeInvite
	if _, err := RegisterUserWithInvite(RegisterParams{
		Username: "nocodeuser",
		Password: "password123",
	}, now); err == nil {
		t.Fatal("invite mode must reject empty invite code")
	}

	// User personal invite succeeds when AllowUserInvite=true
	friend, err := RegisterUserWithInvite(RegisterParams{
		Username:   "friend01",
		Password:   "password123",
		InviteCode: inviter.InviteCode,
	}, now)
	if err != nil {
		t.Fatalf("personal invite registration failed: %v", err)
	}
	if friend.InvitedBy != inviter.Id || friend.InvitedByName != inviter.Username {
		t.Fatalf("unexpected inviter info: by=%d name=%q", friend.InvitedBy, friend.InvitedByName)
	}
	reloadedInviter, _ := GetUserById(inviter.Id)
	if reloadedInviter.InviteCount != 1 {
		t.Fatalf("inviter InviteCount = %d, want 1", reloadedInviter.InviteCount)
	}

	// Disabling AllowUserInvite blocks personal invite codes
	common.AllowUserInvite = false
	if _, err := RegisterUserWithInvite(RegisterParams{
		Username:   "friend02",
		Password:   "password123",
		InviteCode: inviter.InviteCode,
	}, now); err == nil {
		t.Fatal("disabled AllowUserInvite must reject personal invite code")
	}

	// Open mode allows registration without invite code
	common.RegisterMode = common.RegisterModeOpen
	openUser, err := RegisterUserWithInvite(RegisterParams{
		Username: "openuser",
		Password: "password123",
	}, now)
	if err != nil || openUser.Role != common.RoleCommonUser {
		t.Fatalf("open registration failed: user=%+v err=%v", openUser, err)
	}

	// Closed mode blocks all registrations
	common.RegisterMode = common.RegisterModeClosed
	if _, err := RegisterUserWithInvite(RegisterParams{
		Username: "closeduser",
		Password: "password123",
	}, now); err == nil {
		t.Fatal("closed mode must block registration")
	}
}

func TestMemberStatsAndListFiltering(t *testing.T) {
	openMemberTestDB(t)
	now := time.Now()

	users := []*User{
		{Username: "adm1", Password: "password123", Role: common.RoleAdminUser, Status: common.UserStatusEnabled},
		{Username: "vip_live", Password: "password123", Role: common.RoleVipUser, VipExpireAt: now.AddDate(0, 0, 10).Unix(), Status: common.UserStatusEnabled},
		{Username: "vip_old", Password: "password123", Role: common.RoleVipUser, VipExpireAt: now.AddDate(0, 0, -2).Unix(), Status: common.UserStatusEnabled},
		{Username: "banned_u", Password: "password123", Role: common.RoleCommonUser, Status: common.UserStatusDisabled, Remark: "spam"},
	}
	for _, u := range users {
		if err := u.Insert(); err != nil {
			t.Fatal(err)
		}
	}

	stats := GetMemberStats(now)
	if stats.Total != 4 || stats.Admin != 1 || stats.ActiveVip != 1 || stats.ExpiredVip != 1 || stats.Disabled != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	vips, total, err := ListMembers("", "vip", 0, 1, 10, now)
	if err != nil || total != 1 || vips[0].Username != "vip_live" {
		t.Fatalf("expected 1 active vip, got total=%d items=%+v err=%v", total, vips, err)
	}

	expired, total, err := ListMembers("", "vip_expired", 0, 1, 10, now)
	if err != nil || total != 1 || expired[0].Username != "vip_old" {
		t.Fatalf("expected 1 expired vip, got total=%d items=%+v err=%v", total, expired, err)
	}

	searched, total, err := ListMembers("spam", "", common.UserStatusDisabled, 1, 10, now)
	if err != nil || total != 1 || searched[0].Username != "banned_u" {
		t.Fatalf("expected banned_u by remark search, got total=%d items=%+v err=%v", total, searched, err)
	}
}
