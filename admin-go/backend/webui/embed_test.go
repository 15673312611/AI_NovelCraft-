//go:build embedded_admin_frontend

package webui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestMountServesRootRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	Mount(router)

	for _, route := range []string{"/", "/login"} {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected %s to return 200, got %d", route, rec.Code)
		}
	}
}

func TestMountRedirectsLegacyAdminEntry(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	Mount(router)

	for _, route := range []string{"/admin", "/admin/"} {
		req := httptest.NewRequest(http.MethodGet, route, nil)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("expected %s to return 302, got %d", route, rec.Code)
		}
		if got := rec.Header().Get("Location"); got != "/login" {
			t.Fatalf("expected %s to redirect to /login, got %q", route, got)
		}
	}
}

func TestMountDoesNotHijackAdminAPIPaths(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	Mount(router)

	req := httptest.NewRequest(http.MethodGet, "/admin/auth/login", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected /admin/auth/login to remain 404 for GET fallback, got %d", rec.Code)
	}
}

func TestMountServesRuntimePatchAssetAndInjectsItIntoIndex(t *testing.T) {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	Mount(router)

	indexReq := httptest.NewRequest(http.MethodGet, "/", nil)
	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, indexReq)

	if indexRec.Code != http.StatusOK {
		t.Fatalf("expected / to return 200, got %d", indexRec.Code)
	}
	if !bytes.Contains(indexRec.Body.Bytes(), []byte(`/runtime-admin-patch.js`)) {
		t.Fatalf("expected index.html to inject runtime-admin-patch.js")
	}

	assetReq := httptest.NewRequest(http.MethodGet, "/runtime-admin-patch.js", nil)
	assetRec := httptest.NewRecorder()
	router.ServeHTTP(assetRec, assetReq)

	if assetRec.Code != http.StatusOK {
		t.Fatalf("expected runtime-admin-patch.js to return 200, got %d", assetRec.Code)
	}
	if !bytes.Contains(assetRec.Body.Bytes(), []byte(`admin_auth_notice`)) {
		t.Fatalf("expected runtime-admin-patch.js to contain auth notice handling")
	}
}
