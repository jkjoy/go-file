package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestStaticAssetCacheHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/public/static/:file", GetStaticFile)
	r.GET("/public/lib/:file", GetLibFile)

	reqVersioned := httptest.NewRequest(http.MethodGet, "/public/static/app.css?v=abc123", nil)
	resVersioned := httptest.NewRecorder()
	r.ServeHTTP(resVersioned, reqVersioned)
	if resVersioned.Code != http.StatusOK {
		t.Fatalf("expected 200 for app.css, got %d", resVersioned.Code)
	}
	if cc := resVersioned.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("expected immutable Cache-Control for versioned asset, got %q", cc)
	}

	reqUnversioned := httptest.NewRequest(http.MethodGet, "/public/static/main.js", nil)
	resUnversioned := httptest.NewRecorder()
	r.ServeHTTP(resUnversioned, reqUnversioned)
	if resUnversioned.Code != http.StatusOK {
		t.Fatalf("expected 200 for main.js, got %d", resUnversioned.Code)
	}
	if cc := resUnversioned.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
		t.Fatalf("unexpected Cache-Control for unversioned asset: %q", cc)
	}

	reqLib := httptest.NewRequest(http.MethodGet, "/public/lib/qrious.min.js", nil)
	resLib := httptest.NewRecorder()
	r.ServeHTTP(resLib, reqLib)
	if resLib.Code != http.StatusOK {
		t.Fatalf("expected 200 for qrious.min.js, got %d", resLib.Code)
	}
	if cc := resLib.Header().Get("Cache-Control"); cc != "public, max-age=604800" {
		t.Fatalf("unexpected Cache-Control for lib asset: %q", cc)
	}
}
