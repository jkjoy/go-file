package common

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func TestBuildBreadcrumbs(t *testing.T) {
	root := BuildBreadcrumbs("/explorer", "/", "根目录")
	if len(root) != 1 || root[0].Name != "根目录" || root[0].Link != "/explorer" || !root[0].Current {
		t.Fatalf("unexpected root breadcrumbs: %+v", root)
	}

	nested := BuildBreadcrumbs("/explorer", "/docs/2026/report dir/", "根目录")
	if len(nested) != 4 {
		t.Fatalf("got %d crumbs, want 4: %+v", len(nested), nested)
	}
	if nested[0].Current || nested[1].Current || nested[2].Current || !nested[3].Current {
		t.Fatalf("only last crumb must be current: %+v", nested)
	}
	if nested[1].Link != "/explorer?path=docs" || nested[2].Link != "/explorer?path=docs%2F2026" {
		t.Fatalf("unexpected nested links: %+v", nested)
	}
	if nested[3].Name != "report dir" || nested[3].Link != "/explorer?path=docs%2F2026%2Freport+dir" {
		t.Fatalf("unexpected escaped last crumb: %+v", nested[3])
	}
}

func TestRenderPageProvidesSharedContext(t *testing.T) {
	previousOptions := OptionMap
	t.Cleanup(func() { OptionMap = previousOptions })
	OptionMap = map[string]string{"WebsiteName": "Test Files"}

	renderer, err := NewPageRenderer(fstest.MapFS{
		"public/index.html": {Data: []byte(`{{.pagePath}}|{{.query}}|{{.username}}|{{.option.WebsiteName}}|{{if .assetVersion}}ok{{end}}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	server := gin.New()
	server.HTMLRender = renderer
	server.GET("/explorer", func(c *gin.Context) {
		c.Set("username", "admin")
		RenderPage(c, http.StatusForbidden, "index.html", nil)
	})
	response := httptest.NewRecorder()
	server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/explorer?query=report", nil))
	if response.Code != http.StatusForbidden {
		t.Fatalf("got status %d, want forbidden", response.Code)
	}
	if got, want := response.Body.String(), "/explorer|report|admin|Test Files|ok"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestEmbeddedTemplatesRenderEveryPageWithoutBulma(t *testing.T) {
	renderer, err := NewPageRenderer(FS)
	if err != nil {
		t.Fatal(err)
	}
	pages := []string{
		"index.html", "explorer.html", "image.html", "login.html", "register.html",
		"manage.html", "help.html", "video.html", "error.html",
		"404.html", "text-copy.html",
	}
	for _, page := range pages {
		for _, populated := range []bool{false, true} {
			t.Run(page+"/"+map[bool]string{false: "empty", true: "populated"}[populated], func(t *testing.T) {
				files := []gin.H{}
				if populated {
					files = append(files, gin.H{
						"Id": 1, "Filename": "report 'test'.pdf", "Description": "Quarterly report",
						"Uploader": "admin", "Link": "2026-12/report.pdf", "Time": "2026-12-09 10:00:00",
						"DownloadCounter": 3, "Name": "report.pdf", "IsFolder": false,
						"Size": "4 KB", "ModifiedTime": "2026-12-09 10:00:00",
					})
				}
				data := gin.H{
					"pagePath": "/", "query": "report & notes", "assetVersion": "abc123",
					"files": files, "isQuery": populated, "username": "admin", "isAdmin": true,
					"page": 0, "prev": 0, "next": 1, "message": "Test message",
					"content": "Text file content", "videoName": "Demo", "videoPath": "video?path=demo.mp4",
					"breadcrumbs":            BuildBreadcrumbs("/explorer", "docs/2026", "根目录"),
					"FileUploadPermission":   RoleGuestUser,
					"FileDownloadPermission": RoleGuestUser,
					"ImageUploadPermission":  RoleGuestUser,
					"ImageDownloadPermission": RoleGuestUser,
					"StatEnabled":            true,
					"StatRetentionDays":      30,
					"RegisterMode":           RegisterModeInvite,
					"AllowUserInvite":        true,
					"registerMode":           RegisterModeInvite,
					"inviteCode":             "TESTCODE",
					"option": map[string]string{
						"WebsiteName": "Test Files", "FooterInfo": "", "Notice": "", "Version": "test",
						"RegisterMode": RegisterModeInvite,
					},
				}
				if page == "explorer.html" && populated {
					data["readmeFileLink"] = "explorer?path=README.md"
				}
				response := httptest.NewRecorder()
				if err := renderer.Instance(page, data).Render(response); err != nil {
					t.Fatal(err)
				}
				body := response.Body.String()
				if !strings.Contains(body, "<!DOCTYPE html>") {
					t.Fatal("page did not produce a complete HTML document")
				}
				if strings.Contains(body, "bulma.min.css") {
					t.Fatal("page must not reference removed bulma.min.css")
				}
				if !strings.Contains(body, "/public/static/app.css?v=abc123") {
					t.Fatal("page must reference versioned app.css")
				}
				if strings.Contains(body, "qrious.min.js") {
					t.Fatal("qrious.min.js should be lazy-loaded, not included on initial HTML")
				}
			})
		}
	}
}

func TestManagePageSecurityAndStatsVisibility(t *testing.T) {
	renderer, err := NewPageRenderer(FS)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		isAdmin, statEnabled bool
		wantDashboard        bool
		wantDisabledHint     bool
	}{
		{isAdmin: true, statEnabled: true, wantDashboard: true},
		{isAdmin: true, statEnabled: false, wantDisabledHint: true},
		{isAdmin: false, statEnabled: true},
	} {
		response := httptest.NewRecorder()
		data := gin.H{
			"username": "admin", "isAdmin": tc.isAdmin,
			"StatEnabled": tc.statEnabled, "StatRetentionDays": 30,
			"option": map[string]string{"WebsiteName": "Test Files", "Version": "test"},
		}
		if err := renderer.Instance("manage.html", data).Render(response); err != nil {
			t.Fatal(err)
		}
		body := response.Body.String()
		if got := strings.Contains(body, `id="reqChart"`); got != tc.wantDashboard {
			t.Errorf("admin=%v enabled=%v: dashboard rendered = %v", tc.isAdmin, tc.statEnabled, got)
		}
		if got := strings.Contains(body, "访问统计未启用"); got != tc.wantDisabledHint {
			t.Errorf("admin=%v enabled=%v: disabled hint rendered = %v", tc.isAdmin, tc.statEnabled, got)
		}
		if tc.wantDashboard && !strings.Contains(body, `data-days="30"`) {
			t.Error("range buttons must use the configured retention window")
		}
		if !strings.Contains(body, `id="inputPassword" type="password"`) {
			t.Error("password change input must use type=password")
		}
		if tc.isAdmin && !strings.Contains(body, "DOMPurify.sanitize") {
			t.Error("admin update check must sanitize markdown with DOMPurify")
		}
		if got := strings.Contains(body, `id="memberTab"`); got != tc.isAdmin {
			t.Errorf("admin=%v: memberTab rendered = %v", tc.isAdmin, got)
		}
		if got := strings.Contains(body, `id="inviteTab"`); got != tc.isAdmin {
			t.Errorf("admin=%v: inviteTab rendered = %v", tc.isAdmin, got)
		}
	}
}
