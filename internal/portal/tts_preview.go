package portal

import (
	"net/http"
	"os"
	"strings"
)

func isTTSPreviewPage(path string) bool {
	switch path {
	case "/", "/chat", "/idlechat", "/games", "/living", "/lumina", "/world-poc":
		return true
	}
	return false
}
func (h *handler) ttsPreviewAuthorized(r *http.Request) bool {
	actor, verified := authenticatedActorFromContext(r.Context())
	return h.cfg.AuthMode == AuthModeTailscaleServe && verified && actor != "" &&
		len(strings.TrimSpace(os.Getenv("RENCROW_TTS_PREVIEW_PROXY_TOKEN"))) >= 32 &&
		r.Header.Get("Tailscale-Funnel-Request") == ""
}
func (h *handler) serveTTSPreview(w http.ResponseWriter, r *http.Request) {
	if !h.ttsPreviewAuthorized(r) {
		http.NotFound(w, r)
		return
	}
	token := strings.TrimSpace(os.Getenv("RENCROW_TTS_PREVIEW_PROXY_TOKEN"))
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", 405)
		return
	}
	if r.Header.Get("Origin") == "" || !sameOriginOrNonBrowser(r) {
		http.Error(w, "forbidden", 403)
		return
	}
	r.Header.Del("Authorization")
	r.Header.Del("Cookie")
	r.Header.Del("X-RenCrow-TTS-Preview-Token")
	r.Header.Set("X-RenCrow-TTS-Preview-Token", token)
	r.Header.Set(interactionProfileHeader, interactionProfileForMode(ModeChat))
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	r.URL.Path = "/viewer/tts/preview"
	r.URL.RawQuery = ""
	h.proxy.ServeHTTP(w, r)
}
