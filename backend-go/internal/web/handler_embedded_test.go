//go:build embedded_frontend

package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNewHandlerServesIndexAndClientRoutes(t *testing.T) {
	handler := NewHandler()

	for _, requestPath := range []string{"/", "/login", "/novels/1/writing"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, requestPath, nil)

		handler.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s returned status %d", requestPath, recorder.Code)
		}
		if location := recorder.Header().Get("Location"); location != "" {
			t.Fatalf("GET %s unexpectedly redirected to %q", requestPath, location)
		}

		body, err := io.ReadAll(recorder.Result().Body)
		if err != nil {
			t.Fatalf("read response for %s: %v", requestPath, err)
		}
		if !strings.Contains(string(body), `<div id="root">`) {
			t.Fatalf("GET %s did not return the frontend index", requestPath)
		}
	}
}
