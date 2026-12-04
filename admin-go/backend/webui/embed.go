//go:build embedded_admin_frontend

package webui

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed all:dist
var embeddedFiles embed.FS

var runtimeAdminPatch = []byte(`(() => {
  // Keep a stable marker for the admin auth handoff used by older deployments.
  const key = 'admin_auth_notice';
  if (typeof window !== 'undefined' && window.sessionStorage) {
    window.__adminAuthNoticeKey = key;
  }
})();
`)

func Mount(r *gin.Engine) {
	distFS, err := fs.Sub(embeddedFiles, "dist")
	if err != nil {
		return
	}

	indexHTML, err := fs.ReadFile(distFS, "index.html")
	if err != nil {
		return
	}

	httpFS := http.FS(distFS)
	indexHTML = injectRuntimePatch(indexHTML)

	r.GET("/runtime-admin-patch.js", func(c *gin.Context) {
		c.Data(http.StatusOK, "application/javascript; charset=utf-8", runtimeAdminPatch)
	})

	r.GET("/assets/*filepath", func(c *gin.Context) {
		relativePath := path.Join("assets", strings.TrimPrefix(c.Param("filepath"), "/"))
		serveFileOr404(c, distFS, httpFS, relativePath)
	})

	r.GET("/", func(c *gin.Context) {
		serveIndexHTML(c, indexHTML)
	})

	// Keep the old entrypoint usable after switching the embedded admin UI to root.
	r.GET("/admin", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/login")
	})

	r.GET("/admin/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/login")
	})

	r.NoRoute(func(c *gin.Context) {
		if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
			c.Status(http.StatusNotFound)
			return
		}

		requestPath := c.Request.URL.Path
		if strings.HasPrefix(requestPath, "/admin") {
			c.Status(http.StatusNotFound)
			return
		}

		relativePath := strings.TrimPrefix(requestPath, "/")
		if relativePath == "" {
			serveIndexHTML(c, indexHTML)
			return
		}

		if path.Ext(relativePath) != "" {
			serveFileOr404(c, distFS, httpFS, relativePath)
			return
		}

		serveIndexHTML(c, indexHTML)
	})
}

func injectRuntimePatch(indexHTML []byte) []byte {
	const script = `<script src="/runtime-admin-patch.js"></script>`
	if bytes.Contains(indexHTML, []byte(script)) {
		return indexHTML
	}
	if insertion := bytes.Index(indexHTML, []byte("</head>")); insertion >= 0 {
		result := make([]byte, 0, len(indexHTML)+len(script))
		result = append(result, indexHTML[:insertion]...)
		result = append(result, script...)
		result = append(result, indexHTML[insertion:]...)
		return result
	}
	return append(indexHTML, []byte(script)...)
}

func serveFileOr404(c *gin.Context, distFS fs.FS, httpFS http.FileSystem, relativePath string) {
	cleanPath := strings.TrimPrefix(path.Clean(relativePath), "/")
	if cleanPath == "." || cleanPath == "" {
		c.Status(http.StatusNotFound)
		return
	}

	if _, err := fs.Stat(distFS, cleanPath); err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	c.FileFromFS(cleanPath, httpFS)
}

func serveIndexHTML(c *gin.Context, indexHTML []byte) {
	c.Data(http.StatusOK, "text/html; charset=utf-8", indexHTML)
}
