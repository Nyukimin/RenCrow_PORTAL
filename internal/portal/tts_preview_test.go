package portal

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTTSPreviewDoesNotOpenAnonymousFunnelOrCrossOrigin(t *testing.T) {
	t.Setenv("RENCROW_TTS_PREVIEW_PROXY_TOKEN", strings.Repeat("s", 32))
	cfg := DefaultConfig()
	cfg.AuthMode = AuthModeTailscaleServe
	h, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		method, login, origin string
		funnel                bool
		want                  int
	}{
		{"GET", "", "", false, 401},
		{"GET", "test@example.invalid", "", true, 404},
		{"GET", "test@example.invalid", "", false, 204},
		{"POST", "test@example.invalid", "", false, 403},
		{"POST", "test@example.invalid", "https://other.invalid", false, 403},
	} {
		r := httptest.NewRequest(test.method, "http://portal.invalid/api/tts-preview", nil)
		if test.login != "" {
			r.Header.Set("Tailscale-User-Login", test.login)
		}
		if test.origin != "" {
			r.Header.Set("Origin", test.origin)
		}
		if test.funnel {
			r.Header.Set("Tailscale-Funnel-Request", "true")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.want {
			t.Fatalf("%+v: got %d, body %q", test, w.Code, w.Body.String())
		}
	}
}

func TestTTSPortalSurfacesIncludeSharedControl(t *testing.T) {
	for _, name := range []string{"web/index.html", "web/living/index.html", "web/lumina.html", "web/world-poc.html"} {
		data, err := webFiles.ReadFile(name)
		if err != nil || strings.Count(string(data), "/assets/tts-preview.js") != 1 {
			t.Fatalf("%s is missing the single shared control: %v", name, err)
		}
	}
}
