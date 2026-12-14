package controller

import (
	"bytes"
	"encoding/json"
	"go-file/common"
	"go-file/middleware"
	"go-file/model"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/jinzhu/gorm"
)

func setupMemberRouterTest(t *testing.T) (*gin.Engine, *model.User) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	db, err := gorm.Open("sqlite3", filepath.Join(t.TempDir(), "ctrl_member.db"))
	if err == nil {
		err = db.DB().Ping()
	}
	if err != nil {
		t.Skipf("SQLite is unavailable (requires cgo): %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.InviteCode{}, &model.InviteRecord{}, &model.Option{}).Error; err != nil {
		t.Fatal(err)
	}

	prevDB := model.DB
	prevOptions := common.OptionMap
	prevRegMode := common.RegisterMode
	prevAllowInvite := common.AllowUserInvite
	prevUploadPerm := common.FileUploadPermission

	model.DB = db
	common.RegisterMode = common.RegisterModeInvite
	common.AllowUserInvite = true
	common.FileUploadPermission = common.RoleVipUser
	model.InitOptionMap()

	t.Cleanup(func() {
		model.DB = prevDB
		common.OptionMap = prevOptions
		common.RegisterMode = prevRegMode
		common.AllowUserInvite = prevAllowInvite
		common.FileUploadPermission = prevUploadPerm
		_ = db.Close()
	})

	admin := &model.User{
		Username: "admin",
		Password: "adminpassword",
		Role:     common.RoleAdminUser,
		Status:   common.UserStatusEnabled,
		Token:    "admintoken123",
	}
	if err := admin.Insert(); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	renderer, err := common.NewPageRenderer(common.FS)
	if err != nil {
		t.Fatal(err)
	}
	r.HTMLRender = renderer
	r.Use(sessions.Sessions("session", cookie.NewStore([]byte("test-secret"))))

	r.GET("/register", middleware.ExtractUserInfo(), GetRegisterPage)
	r.GET("/api/invite/check", CheckInviteCode)
	r.POST("/api/register", RegisterAPI)
	r.POST("/api/vip-protected", middleware.FileUploadPermissionCheck(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"success": true})
	})

	basic := r.Group("/api", middleware.ApiAuth())
	basic.GET("/user/self", GetSelfProfile)

	adminGroup := r.Group("/api", middleware.ApiAdminAuth())
	adminGroup.GET("/members", ListMembers)
	adminGroup.POST("/user", CreateUser)
	adminGroup.PUT("/members/:id", UpdateMember)
	adminGroup.DELETE("/members/:id", DeleteMember)
	adminGroup.POST("/invites", CreateInviteCodes)
	adminGroup.GET("/invites", ListInviteCodes)
	adminGroup.PUT("/invites/:id", UpdateInviteCode)
	adminGroup.DELETE("/invites/:id", DeleteInviteCode)
	adminGroup.GET("/invites/records", ListInviteRecords)

	return r, admin
}

func TestEndToEndInviteRegisterMemberAndVipPermission(t *testing.T) {
	r, admin := setupMemberRouterTest(t)

	// 1. Admin generates a VIP invite code
	createInviteBody, _ := json.Marshal(map[string]interface{}{
		"count":      1,
		"customCode": "VIPTEST01",
		"maxUses":    1,
		"role":       common.RoleVipUser,
		"vipDays":    30,
		"remark":     "e2e",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/invites", bytes.NewReader(createInviteBody))
	req.Header.Set("Authorization", "Bearer "+admin.Token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("create invite status=%d body=%s", w.Code, w.Body.String())
	}

	// 2. Register page renders cleanly with prefilled invite code
	pageReq := httptest.NewRequest(http.MethodGet, "/register?code=VIPTEST01", nil)
	pageW := httptest.NewRecorder()
	r.ServeHTTP(pageW, pageReq)
	if pageW.Code != http.StatusOK || !bytes.Contains(pageW.Body.Bytes(), []byte("VIPTEST01")) {
		t.Fatalf("register page failed: status=%d", pageW.Code)
	}

	// 3. Register new VIP user via API
	regBody, _ := json.Marshal(map[string]interface{}{
		"username":        "member_vip",
		"password":        "pass123456",
		"confirmPassword": "pass123456",
		"inviteCode":      "VIPTEST01",
	})
	regReq := httptest.NewRequest(http.MethodPost, "/api/register", bytes.NewReader(regBody))
	regW := httptest.NewRecorder()
	r.ServeHTTP(regW, regReq)
	if regW.Code != http.StatusOK {
		t.Fatalf("register status=%d body=%s", regW.Code, regW.Body.String())
	}
	var regResp struct {
		Success bool    `json:"success"`
		Data    UserDTO `json:"data"`
	}
	if err := json.Unmarshal(regW.Body.Bytes(), &regResp); err != nil || !regResp.Success {
		t.Fatalf("register failed: %s", regW.Body.String())
	}
	if !regResp.Data.IsVipActive {
		t.Fatalf("expected active VIP, got %+v", regResp.Data)
	}

	// Capture session cookie from registration response
	cookies := regW.Result().Cookies()

	// 4. Active VIP passes VIP-protected route
	vipReq := httptest.NewRequest(http.MethodPost, "/api/vip-protected", nil)
	for _, ck := range cookies {
		vipReq.AddCookie(ck)
	}
	vipW := httptest.NewRecorder()
	r.ServeHTTP(vipW, vipReq)
	if vipW.Code != http.StatusOK {
		t.Fatalf("active VIP should pass VIP route, got status=%d body=%s", vipW.Code, vipW.Body.String())
	}

	// 5. Admin expires VIP immediately; existing session must now be denied by VIP route
	expireBody, _ := json.Marshal(map[string]interface{}{
		"role":        common.RoleVipUser,
		"vipMode":     "timestamp",
		"vipExpireAt": time.Now().Add(-time.Hour).Unix(),
	})
	updReq := httptest.NewRequest(http.MethodPut, "/api/members/"+strconv.Itoa(regResp.Data.Id), bytes.NewReader(expireBody))
	updReq.Header.Set("Authorization", "Bearer "+admin.Token)
	updW := httptest.NewRecorder()
	r.ServeHTTP(updW, updReq)
	if updW.Code != http.StatusOK {
		t.Fatalf("update member status=%d body=%s", updW.Code, updW.Body.String())
	}

	expiredReq := httptest.NewRequest(http.MethodPost, "/api/vip-protected", nil)
	for _, ck := range cookies {
		expiredReq.AddCookie(ck)
	}
	expiredW := httptest.NewRecorder()
	r.ServeHTTP(expiredW, expiredReq)
	if expiredW.Code != http.StatusForbidden {
		t.Fatalf("expired VIP must be denied VIP route, got status=%d body=%s", expiredW.Code, expiredW.Body.String())
	}

	// 6. Admin cannot delete or disable self
	delSelfReq := httptest.NewRequest(http.MethodDelete, "/api/members/"+strconv.Itoa(admin.Id), nil)
	delSelfReq.Header.Set("Authorization", "Bearer "+admin.Token)
	delSelfW := httptest.NewRecorder()
	r.ServeHTTP(delSelfW, delSelfReq)
	var delSelfResp struct {
		Success bool `json:"success"`
	}
	_ = json.Unmarshal(delSelfW.Body.Bytes(), &delSelfResp)
	if delSelfResp.Success {
		t.Fatal("admin must not be able to delete self")
	}

	// 7. Admin bans member_vip; their existing session must be rejected by ApiAuth immediately
	banBody, _ := json.Marshal(map[string]interface{}{"status": common.UserStatusDisabled})
	banReq := httptest.NewRequest(http.MethodPut, "/api/members/"+strconv.Itoa(regResp.Data.Id), bytes.NewReader(banBody))
	banReq.Header.Set("Authorization", "Bearer "+admin.Token)
	banW := httptest.NewRecorder()
	r.ServeHTTP(banW, banReq)
	if banW.Code != http.StatusOK {
		t.Fatalf("ban failed: %s", banW.Body.String())
	}

	selfReq := httptest.NewRequest(http.MethodGet, "/api/user/self", nil)
	for _, ck := range cookies {
		selfReq.AddCookie(ck)
	}
	selfW := httptest.NewRecorder()
	r.ServeHTTP(selfW, selfReq)
	if selfW.Code != http.StatusForbidden {
		t.Fatalf("banned user session must be rejected immediately, got status=%d", selfW.Code)
	}
}
