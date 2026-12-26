package main

import (
	"encoding/json"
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

// The GUI passes the status of synk through: fields must not get lost on the way.
func TestStatusKeepsReadOnly(t *testing.T) {
	var st StatusOutput
	if err := json.Unmarshal([]byte(`{"repos":[{"repo":"/x","status":"synced","read_only":true}]}`), &st); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(st)
	if !strings.Contains(string(out), `"read_only":true`) {
		t.Errorf("read_only lost: %s", out)
	}
}
