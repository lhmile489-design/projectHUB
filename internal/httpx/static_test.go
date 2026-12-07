package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func staticWeb() fstest.MapFS {
	return fstest.MapFS{
		"index.html":    &fstest.MapFile{Data: []byte("<html>app</html>"), Mode: 0o644},
		"assets/app.js": &fstest.MapFile{Data: []byte("console.log('app')"), Mode: 0o644},
	}
}

func TestStaticServesIndexAndAssets(t *testing.T) {
	handler := Static(staticWeb())

	index := httptest.NewRecorder()
	handler.ServeHTTP(index, httptest.NewRequest(http.MethodGet, "/", nil))
	if index.Code != http.StatusOK || !strings.Contains(index.Body.String(), "app") {
		t.Fatalf("index status=%d body=%q", index.Code, index.Body.String())
	}
	if got := index.Header().Get("Cache-Control"); got != "no-cache" {
		t.Fatalf("index Cache-Control = %q", got)
	}

	spa := httptest.NewRecorder()
	handler.ServeHTTP(spa, httptest.NewRequest(http.MethodGet, "/projects", nil))
	if spa.Code != http.StatusOK || !strings.Contains(spa.Body.String(), "<html>app</html>") {
		t.Fatalf("SPA fallback status=%d body=%q", spa.Code, spa.Body.String())
	}

	asset := httptest.NewRecorder()
	handler.ServeHTTP(asset, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if asset.Code != http.StatusOK || !strings.Contains(asset.Body.String(), "console.log") {
		t.Fatalf("asset status=%d body=%q", asset.Code, asset.Body.String())
	}
	if got := asset.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("asset Cache-Control = %q", got)
	}
}

func TestStaticNilWebShowsBuildHint(t *testing.T) {
	recorder := httptest.NewRecorder()
	Static(nil).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "bun run build:web") {
		t.Fatalf("status=%d body=%q", recorder.Code, recorder.Body.String())
	}
}
