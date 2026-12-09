package common

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/render"
)

type Breadcrumb struct {
	Name    string
	Link    string
	Current bool
}

// BuildBreadcrumbs turns a slash-delimited relative path into clickable crumbs.
func BuildBreadcrumbs(baseRoute, currentPath, rootLabel string) []Breadcrumb {
	clean := strings.Trim(strings.ReplaceAll(currentPath, "\\", "/"), "/")
	if clean == "" || clean == "." {
		return []Breadcrumb{{Name: rootLabel, Link: baseRoute, Current: true}}
	}
	segments := strings.Split(clean, "/")
	crumbs := make([]Breadcrumb, 0, len(segments)+1)
	crumbs = append(crumbs, Breadcrumb{Name: rootLabel, Link: baseRoute})

	var acc []string
	for _, seg := range segments {
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		acc = append(acc, seg)
		rel := strings.Join(acc, "/")
		crumbs = append(crumbs, Breadcrumb{
			Name: seg,
			Link: baseRoute + "?path=" + url.QueryEscape(rel),
		})
	}
	crumbs[len(crumbs)-1].Current = true
	return crumbs
}

var cachedAssetVersion = computeAssetVersion(FS)

func computeAssetVersion(source fs.FS) string {
	paths, err := fs.Glob(source, "public/static/*")
	if err != nil || len(paths) == 0 {
		return Version
	}
	sort.Strings(paths)
	h := sha256.New()
	for _, p := range paths {
		data, err := fs.ReadFile(source, p)
		if err != nil {
			continue
		}
		h.Write([]byte(p))
		h.Write([]byte{0})
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:10]
}

// RenderPage populates shared layout context before rendering an HTML template.
func RenderPage(c *gin.Context, status int, name string, data gin.H) {
	if data == nil {
		data = gin.H{}
	}
	data["pagePath"] = c.Request.URL.Path
	data["query"] = c.Query("query")
	data["assetVersion"] = cachedAssetVersion
	if _, ok := data["option"]; !ok {
		data["option"] = OptionMap
	}
	if _, ok := data["username"]; !ok {
		data["username"] = c.GetString("username")
	}
	c.HTML(status, name, data)
}

type PageRenderer struct {
	templates *template.Template
}

// NewPageRenderer loads the unified embedded HTML templates.
func NewPageRenderer(source fs.FS) (*PageRenderer, error) {
	pages, err := template.New("").Funcs(template.FuncMap{
		"unescape": UnescapeHTML,
	}).ParseFS(source, "public/*.html")
	if err != nil {
		return nil, fmt.Errorf("load templates: %w", err)
	}
	return &PageRenderer{templates: pages}, nil
}

func (r *PageRenderer) Instance(name string, data interface{}) render.Render {
	return render.HTML{Template: r.templates, Name: name, Data: data}
}
