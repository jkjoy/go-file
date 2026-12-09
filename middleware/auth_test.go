package middleware

import (
	"go-file/common"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
)

func TestWebAuthAndPermissionErrorsRenderPages(t *testing.T) {
	previousOptions := common.OptionMap
	t.Cleanup(func() { common.OptionMap = previousOptions })
	common.OptionMap = map[string]string{"WebsiteName": "Test"}

	renderer, err := common.NewPageRenderer(fstest.MapFS{
		"public/login.html": {Data: []byte("login: {{.message}}")},
		"public/error.html": {Data: []byte("error: {{.message}}")},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := gin.New()
	server.HTMLRender = renderer
	server.Use(sessions.Sessions("session", cookie.NewStore([]byte("auth-test-key"))))
	server.GET("/manage", WebAuth(), func(c *gin.Context) { t.Error("unauthenticated request reached handler") })
	server.GET("/explorer", func(c *gin.Context) {
		session := sessions.Default(c)
		session.Set("username", "visitor")
		session.Set("role", common.RoleCommonUser)
		permissionCheckHelper(c, common.RoleAdminUser)
	})

	for _, tc := range []struct{ path, wantPrefix string }{
		{"/manage", "login: "},
		{"/explorer", "error: "},
	} {
		t.Run(tc.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != http.StatusForbidden {
				t.Fatalf("got status %d, want 403", response.Code)
			}
			if got := response.Body.String(); len(got) <= len(tc.wantPrefix) || got[:len(tc.wantPrefix)] != tc.wantPrefix {
				t.Fatalf("got body %q, want prefix %q", got, tc.wantPrefix)
			}
		})
	}
}
