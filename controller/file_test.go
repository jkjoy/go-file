package controller

import (
	"bytes"
	"encoding/json"
	"go-file/common"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestUploadFileReturnsJSONOKWithoutRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tempDir := t.TempDir()
	prevExplorerRoot := common.ExplorerRootPath
	prevCacheEnabled := common.ExplorerCacheEnabled
	t.Cleanup(func() {
		common.ExplorerRootPath = prevExplorerRoot
		common.ExplorerCacheEnabled = prevCacheEnabled
	})
	common.ExplorerRootPath = tempDir
	common.ExplorerCacheEnabled = false

	r := gin.New()
	r.POST("/api/file", UploadFile)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("path", "/"); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("description", "test upload"); err != nil {
		t.Fatal(err)
	}
	part, err := writer.CreateFormFile("file", "hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("hello world")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/file", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d (Location=%q, body=%q)", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}

	var resp struct {
		Success bool     `json:"success"`
		Message string   `json:"message"`
		Data    []string `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("expected JSON response, got error %v (body=%q)", err, rec.Body.String())
	}
	if !resp.Success {
		t.Fatalf("expected success=true, got %+v", resp)
	}
	if len(resp.Data) != 1 || !strings.HasSuffix(resp.Data[0], "/hello.txt") {
		t.Fatalf("unexpected uploaded links: %+v", resp.Data)
	}

	savedPath := filepath.Join(tempDir, resp.Data[0])
	content, err := os.ReadFile(savedPath)
	if err != nil {
		t.Fatalf("expected uploaded file at %s, got err: %v", savedPath, err)
	}
	if string(content) != "hello world" {
		t.Fatalf("unexpected file content: %q", string(content))
	}
}
