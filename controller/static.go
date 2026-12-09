package controller

import (
	"go-file/common"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

func serveEmbeddedAsset(c *gin.Context, dir string, maxAge string) {
	name := filepath.Base(c.Param("file"))
	if name == "." || name == "/" || strings.Contains(name, "..") {
		c.Status(http.StatusBadRequest)
		return
	}
	c.Header("Cache-Control", maxAge)
	c.FileFromFS("public/"+dir+"/"+name, http.FS(common.FS))
}

func GetStaticFile(c *gin.Context) {
	cacheControl := "public, max-age=3600"
	if c.Query("v") != "" {
		cacheControl = "public, max-age=31536000, immutable"
	}
	serveEmbeddedAsset(c, "static", cacheControl)
}

func GetLibFile(c *gin.Context) {
	serveEmbeddedAsset(c, "lib", "public, max-age=604800")
}

func GetIconFile(c *gin.Context) {
	serveEmbeddedAsset(c, "icon", "public, max-age=604800")
}
