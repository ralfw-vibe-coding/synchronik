package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The page imports "/wails/runtime.js"; without it every view stays empty.
func TestAssetsServePageAndRuntime(t *testing.T) {
	h := application.BundledAssetFileServer(assets)
	for path, want := range map[string]string{
		"/index.html":       `from "/wails/runtime.js"`,
		"/wails/runtime.js": "ByName",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: status %d, contains %q: %v", path, rec.Code, want, strings.Contains(rec.Body.String(), want))
		}
	}
}
