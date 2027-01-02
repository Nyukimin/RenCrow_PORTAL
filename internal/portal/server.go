package portal

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Nyukimin/RenCrow_PORTAL/internal/buildinfo"
)

//go:embed web/*
var webFiles embed.FS

const (
	interactionProfileHeader   = "X-RenCrow-Interaction-Profile"
	tailscaleUserLoginHeader   = "Tailscale-User-Login"
	authenticatedActorHeader   = "X-RenCrow-Authenticated-Actor"
	tailscaleActorPrefix       = "tailscale-sha256:"
	tailscaleUserLoginMaxBytes = 256
	controlBodyLimit           = 2 << 20
	sttBodyLimit               = 65 << 20
	viewerSendBodyLimit        = 121 << 20
)

type authenticatedActorContextKey struct{}

type handler struct {
	cfg        Config
	coreURL    *url.URL
	proxy      *httputil.ReverseProxy
	page       *template.Template
	luminaPage *template.Template
	assets     http.Handler
	readiness  *http.Client
}

type pageData struct {
	Mode                  Mode
	Surface               string
	BodyClass             string
	HTMLClass             string
	BoardURL              string
	BoardLabel            string
	BoardConfigured       bool
	ShowCharacterSwitcher bool
	ShowChatAvatar        bool
	ShowKuroMidoriAvatars bool
}

// NewHandlerはPORTALのHTTP handlerを構築する。
func NewHandler(cfg Config) (http.Handler, error) {
	cfg = cfg.normalized()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	coreURL, err := url.Parse(cfg.CoreURL)
	if err != nil {
		return nil, fmt.Errorf("core_urlを解析する: %w", err)
	}
	pageBytes, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		return nil, fmt.Errorf("PORTAL HTMLを読む: %w", err)
	}
	page, err := template.New("index").Parse(string(pageBytes))
	if err != nil {
		return nil, fmt.Errorf("PORTAL HTMLを解析する: %w", err)
	}
	luminaBytes, err := webFiles.ReadFile("web/lumina.html")
	if err != nil {
		return nil, fmt.Errorf("Lumina HTMLを読む: %w", err)
	}
	luminaPage, err := template.New("lumina").Parse(string(luminaBytes))
	if err != nil {
		return nil, fmt.Errorf("Lumina HTMLを解析する: %w", err)
	}
	assetFS, err := fs.Sub(webFiles, "web")
	if err != nil {
		return nil, fmt.Errorf("PORTAL asset FSを作る: %w", err)
	}
	h := &handler{
		cfg:        cfg,
		coreURL:    coreURL,
		page:       page,
		luminaPage: luminaPage,
		assets:     http.FileServer(http.FS(assetFS)),
		readiness:  &http.Client{Timeout: 3 * time.Second},
	}
	h.proxy = &httputil.ReverseProxy{
		Director:      h.directProxyRequest,
		FlushInterval: -1,
		ModifyResponse: func(response *http.Response) error {
			stripUntrustedIdentityHeaders(response.Header)
			stripUntrustedIdentityHeaders(response.Trailer)
			response.Header.Del(authenticatedActorHeader)
			if response.Request != nil {
				if actor, ok := authenticatedActorFromContext(response.Request.Context()); ok {
					response.Header.Set(authenticatedActorHeader, actor)
				}
			}
			if response.Request != nil && response.Request.URL.Path == "/viewer/games/observer" {
				response.Header.Del("Content-Security-Policy")
				response.Header.Del("Referrer-Policy")
				response.Header.Del("X-Content-Type-Options")
				response.Header.Del("X-Frame-Options")
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, proxyErr error) {
			http.Error(w, "COREへ接続できません: "+proxyErr.Error(), http.StatusBadGateway)
		},
	}
	// PORTAL が自身で拒否したリクエストと CORE へ到達できなかったリクエストは
	// CORE のログに現れない。PORTAL が唯一の証拠元であるため記録する。
	return withAccessLog(newAccessLogger(nil), h), nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w)
	if isProtectedPortalPath(r.URL.Path) {
		authenticatedRequest, ok := h.authorizePortalRequest(w, r)
		if !ok {
			return
		}
		r = authenticatedRequest
		if !isPortalProxyPath(r.URL.Path) {
			if actor, ok := authenticatedActorFromContext(r.Context()); ok {
				w.Header().Set(authenticatedActorHeader, actor)
			}
		}
	}
	switch {
	case r.URL.Path == "/" || r.URL.Path == "/idlechat" || r.URL.Path == "/chat" || r.URL.Path == "/games":
		h.servePage(w, r)
	case r.URL.Path == "/lumina":
		h.serveLumina(w, r)
	case r.URL.Path == "/world-poc":
		h.serveWorldPOCAsset(w, r, "web/world-poc.html", "text/html; charset=utf-8")
	case r.URL.Path == "/world-poc.js":
		h.serveWorldPOCAsset(w, r, "web/world-poc.js", "text/javascript; charset=utf-8")
	case r.URL.Path == "/world-poc.css":
		h.serveWorldPOCAsset(w, r, "web/world-poc.css", "text/css; charset=utf-8")
	case r.URL.Path == "/dev-story-player":
		h.serveDevStoryPlayerPage(w, r)
	case r.URL.Path == "/dev-story-player.js":
		h.serveDevStoryPlayerAsset(w, r, "web/dev-story-player.js", "text/javascript; charset=utf-8")
	case r.URL.Path == "/health/live":
		payload := map[string]any{
			"ok": true, "status": "live", "service": "rencrow-portal", "runtime": "go",
		}
		addBuildIdentity(r, payload)
		writeJSON(w, http.StatusOK, payload)
	case r.URL.Path == "/health/ready":
		h.serveReadiness(w, r)
	case strings.HasPrefix(r.URL.Path, "/assets/"):
		assetPath := path.Clean(strings.TrimPrefix(r.URL.Path, "/assets"))
		if isWorldPOCAssetPath(assetPath) {
			http.NotFound(w, r)
			return
		}
		r.URL.Path = strings.TrimPrefix(r.URL.Path, "/assets")
		h.assets.ServeHTTP(w, r)
	case strings.HasPrefix(r.URL.Path, "/api/"):
		if r.URL.Path == "/api/other" || strings.HasPrefix(r.URL.Path, "/api/other/") {
			h.serveOtherAPI(w, r)
		} else if r.URL.Path == "/api/world-poc" || strings.HasPrefix(r.URL.Path, "/api/world-poc/") {
			h.serveWorldPOCAPI(w, r)
		} else if r.URL.Path == "/api/dev-story-player" || strings.HasPrefix(r.URL.Path, "/api/dev-story-player/") {
			h.serveDevStoryPlayerAPI(w, r)
		} else {
			h.serveAPI(w, r)
		}
	case r.URL.Path == "/viewer/games/observer" || strings.HasPrefix(r.URL.Path, "/viewer/games/observer-api/"):
		h.serveGamesObserverProxy(w, r)
	default:
		http.NotFound(w, r)
	}
}

func isWorldPOCAssetPath(path string) bool {
	switch path {
	case "/world-poc.html", "/world-poc.js", "/world-poc.css":
		return true
	default:
		return false
	}
}

func isPortalProxyPath(path string) bool {
	return strings.HasPrefix(path, "/api/") ||
		path == "/viewer/games/observer" ||
		strings.HasPrefix(path, "/viewer/games/observer-api/")
}

func isProtectedPortalPath(path string) bool {
	switch path {
	case "/", "/idlechat", "/chat", "/games", "/lumina", "/world-poc", "/world-poc.js", "/world-poc.css":
		return true
	case "/dev-story-player", "/dev-story-player.js":
		return true
	}
	return strings.HasPrefix(path, "/assets/") ||
		strings.HasPrefix(path, "/api/") ||
		path == "/viewer/games/observer" ||
		strings.HasPrefix(path, "/viewer/games/observer-api/")
}

func (h *handler) serveWorldPOCAsset(w http.ResponseWriter, r *http.Request, assetPath, contentType string) {
	if !h.cfg.EnableWorldPOC {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	content, err := webFiles.ReadFile(assetPath)
	if err != nil {
		http.Error(w, "World PoC assetを読み込めません", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(content)
}

func (h *handler) serveWorldPOCAPI(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.EnableWorldPOC {
		http.NotFound(w, r)
		return
	}
	if r.URL.Path != "/api/world-poc/viewer/world/snapshot" && r.URL.Path != "/api/world-poc/viewer/world/stream" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == "/api/world-poc/viewer/world/snapshot" && r.URL.RawQuery != "" {
		http.Error(w, "unexpected query", http.StatusBadRequest)
		return
	}
	if r.URL.Path == "/api/world-poc/viewer/world/stream" && !validWorldPOCStreamQuery(r.URL.RawQuery) {
		http.Error(w, "invalid after_revision", http.StatusBadRequest)
		return
	}
	r.Header.Set(interactionProfileHeader, "portal-world-poc")
	r.URL.Path = strings.TrimPrefix(r.URL.Path, "/api/world-poc")
	h.proxy.ServeHTTP(w, r)
}

func (h *handler) serveDevStoryPlayerPage(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.EnableDevStoryPlayer {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	content, err := webFiles.ReadFile("web/dev-story-player.html")
	if err != nil {
		http.Error(w, "dev story player HTMLを読み込めません", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(content)
}

func (h *handler) serveDevStoryPlayerAsset(w http.ResponseWriter, r *http.Request, assetPath, contentType string) {
	if !h.cfg.EnableDevStoryPlayer {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	content, err := webFiles.ReadFile(assetPath)
	if err != nil {
		http.Error(w, "dev story player assetを読み込めません", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(content)
}

// devStoryPlayerActionRequest はブラウザ発actionの実値（option_id）だけを受け取る。
// identity（package_id/revision/presentation_sha256）は要求bodyから取らず、owner側で確定させる。
type devStoryPlayerActionRequest struct {
	Action   string `json:"action"`
	OptionID string `json:"option_id"`
}

// devStoryPlayerActionResult はownerの決定的receiptをそのまま転記する応答（状態をPORTALで再計算しない）。
type devStoryPlayerActionResult struct {
	Action        string          `json:"action"`
	OwnerCommand  []string        `json:"owner_command"`
	OwnerExitCode int             `json:"owner_exit_code"`
	Status        string          `json:"status"`
	Detail        string          `json:"detail,omitempty"`
	OwnerOutput   string          `json:"owner_output"`
	Session       json.RawMessage `json:"session"`
}

func (h *handler) serveDevStoryPlayerAPI(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.EnableDevStoryPlayer {
		http.NotFound(w, r)
		return
	}
	// dev専用のaction route（既存 /api/dev-story-player prefix内）。ブラウザ発の操作を既存owner経路へ渡す。
	// 以下のファイル配信は GET/HEAD のみ（非GETは405）という既存pinのまま変更しない。
	if r.URL.Path == devStoryPlayerActionPath && r.Method == http.MethodPost {
		h.serveDevStoryPlayerAction(w, r)
		return
	}
	// action pathのGET/HEADはownerが書いたsession実体を読み戻す（UIのloadSession読み出し経路）。
	if r.URL.Path == devStoryPlayerActionPath && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		h.serveDevStoryPlayerSessionRead(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	devPath := strings.TrimSpace(h.cfg.DevStoryPlayerPath)
	if devPath == "" {
		http.NotFound(w, r)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/api/dev-story-player")
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	filePath := filepath.Join(devPath, rest)
	fi, err := os.Stat(filePath)
	if err != nil || fi.IsDir() {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		http.Error(w, "package fileを読み込めません", http.StatusInternalServerError)
		return
	}
	contentType := http.DetectContentType(data)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}

func (h *handler) serveOtherAPI(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/api/other/viewer/surface-presence" {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawQuery != "" {
		http.Error(w, "unexpected query", http.StatusBadRequest)
		return
	}
	if !sameOriginOrNonBrowser(r) {
		http.Error(w, "cross-origin controlは許可されていません", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, controlBodyLimit)
	r.Header.Set("X-RenCrow-Client", "RenCrow_PORTAL")
	r.Header.Set(interactionProfileHeader, "portal-other")
	r.URL.Path = "/viewer/surface-presence"
	h.proxy.ServeHTTP(w, r)
}

func validWorldPOCStreamQuery(rawQuery string) bool {
	query, err := url.ParseQuery(rawQuery)
	if err != nil || len(query) != 1 {
		return false
	}
	revisions := query["after_revision"]
	if len(revisions) != 1 {
		return false
	}
	revision, err := strconv.ParseUint(revisions[0], 10, 64)
	return err == nil && strconv.FormatUint(revision, 10) == revisions[0]
}

func (h *handler) serveLumina(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	if err := h.luminaPage.Execute(w, nil); err != nil {
		http.Error(w, "Lumina画面を生成できません", http.StatusInternalServerError)
	}
}

func (h *handler) authorizePortalRequest(w http.ResponseWriter, r *http.Request) (*http.Request, bool) {
	if h.cfg.AuthMode != AuthModeTailscaleServe {
		return r, true
	}
	actor, ok := authenticatedActorForRequest(r)
	if !ok {
		w.Header().Del(authenticatedActorHeader)
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return nil, false
	}
	return r.WithContext(context.WithValue(r.Context(), authenticatedActorContextKey{}, actor)), true
}

func authenticatedActorForRequest(r *http.Request) (string, bool) {
	values := headerValues(r.Header, tailscaleUserLoginHeader)
	if len(values) != 1 {
		return "", false
	}
	login := strings.TrimSpace(values[0])
	if len(login) == 0 || len(login) > tailscaleUserLoginMaxBytes || strings.ContainsRune(login, ',') {
		return "", false
	}
	for _, character := range login {
		if unicode.IsControl(character) || unicode.IsSpace(character) {
			return "", false
		}
	}
	digest := sha256.Sum256([]byte(login))
	return tailscaleActorPrefix + hex.EncodeToString(digest[:]), true
}

func headerValues(header http.Header, name string) []string {
	var values []string
	for key, headerValues := range header {
		if strings.EqualFold(key, name) {
			values = append(values, headerValues...)
		}
	}
	return values
}

func authenticatedActorFromContext(ctx context.Context) (string, bool) {
	actor, ok := ctx.Value(authenticatedActorContextKey{}).(string)
	return actor, ok && actor != ""
}

func stripUntrustedIdentityHeaders(header http.Header) {
	for name := range header {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "tailscale-user-") || strings.EqualFold(name, authenticatedActorHeader) {
			delete(header, name)
		}
	}
}

func (h *handler) servePage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	mode, ok := h.modeFromRequest(r)
	if !ok || !h.cfg.modeEnabled(mode) {
		http.Error(w, "mode is disabled", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	data := pageData{
		Mode:                  mode,
		Surface:               string(mode),
		BodyClass:             "theme-modern portal-room-mode room-stage room-mode room-chat-mode room-partner-shiro",
		HTMLClass:             "portal-chat-fixed-canvas",
		ShowCharacterSwitcher: mode == ModeChat,
		ShowChatAvatar:        mode == ModeChat,
		ShowKuroMidoriAvatars: mode != ModeIdleChat,
	}
	if mode == ModeIdleChat {
		data.BodyClass = "theme-modern portal-room-mode room-stage room-mode room-idlechat-mode room-partner-shiro portal-idlechat-mode"
	}
	if mode == ModeGames {
		data.BodyClass = "theme-modern portal-games-mode"
		data.HTMLClass = ""
	}
	data.BoardURL = h.cfg.BoardURL
	data.BoardConfigured = data.BoardURL != ""
	data.BoardLabel = "BOARD"
	if !data.BoardConfigured {
		data.BoardURL = "http://127.0.0.1:18792/"
		data.BoardLabel = "BOARD（この端末）"
	}
	if err := h.page.Execute(w, data); err != nil {
		http.Error(w, "PORTAL HTMLを生成できません", http.StatusInternalServerError)
	}
}

func (h *handler) modeFromRequest(r *http.Request) (Mode, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("mode"))
	if raw == "" {
		raw = strings.Trim(r.URL.Path, "/")
	}
	if raw == "" {
		return h.cfg.DefaultMode, true
	}
	return canonicalMode(Mode(raw))
}

func (h *handler) serveAPI(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/")
	modeText, targetPath, ok := strings.Cut(rest, "/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	mode, ok := canonicalMode(Mode(modeText))
	if !ok {
		http.Error(w, "mode is disabled", http.StatusForbidden)
		return
	}
	targetPath = "/" + targetPath
	if !h.cfg.modeEnabled(mode) {
		http.Error(w, "mode is disabled", http.StatusForbidden)
		return
	}
	if !portalEndpointAllowed(mode, r.Method, targetPath) {
		http.Error(w, "このmodeでは許可されていない操作です", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost || targetPath == "/stt" {
		if !sameOriginOrNonBrowser(r) {
			http.Error(w, "cross-origin controlは許可されていません", http.StatusForbidden)
			return
		}
	}
	if r.Method == http.MethodPost {
		bodyLimit := int64(controlBodyLimit)
		if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
			switch targetPath {
			case "/viewer/send":
				// CORE accepts up to 120 MiB of attachments. Keep one MiB for
				// multipart boundaries and metadata while retaining the smaller
				// limit for ordinary control requests.
				bodyLimit = viewerSendBodyLimit
			case "/stt/chat-input":
				// CORE reads up to 64 MiB for one STT WAV. Keep one MiB for
				// multipart boundaries and metadata.
				bodyLimit = sttBodyLimit
			}
		}
		r.Body = http.MaxBytesReader(w, r.Body, bodyLimit)
	}
	r.Header.Set(interactionProfileHeader, interactionProfileForMode(mode))
	r.URL.Path = targetPath
	h.proxy.ServeHTTP(w, r)
}

func interactionProfileForMode(mode Mode) string {
	if mode == ModeChat {
		return "portal-chat"
	}
	if mode == ModeGames {
		return "portal-games"
	}
	return "portal-idlechat"
}

func portalEndpointAllowed(mode Mode, method, path string) bool {
	if mode == ModeGames {
		return portalGamesEndpointAllowed(method, path)
	}
	readEndpoints := map[string]bool{
		"/health":                  true,
		"/viewer/events":           true,
		"/viewer/idlechat/status":  true,
		"/viewer/runtime-config":   true,
		"/viewer/character-states": true,
	}
	if method == http.MethodGet && readEndpoints[path] {
		return true
	}
	if method == http.MethodPost && path == "/viewer/surface-presence" {
		return true
	}
	if mode == ModeIdleChat && method == http.MethodPost && path == "/viewer/idlechat/playback" {
		return true
	}
	if mode != ModeChat {
		return false
	}
	if method == http.MethodGet {
		switch path {
		case "/viewer/conversation/events", "/viewer/tts/audio", "/stt":
			return true
		default:
			return false
		}
	}
	if method != http.MethodPost {
		return false
	}
	switch path {
	case "/viewer/send",
		"/viewer/recipient-selection",
		"/viewer/active-control",
		"/viewer/tts/playback-ack",
		"/stt/chat-input":
		return true
	default:
		return false
	}
}

func portalGamesEndpointAllowed(method, path string) bool {
	if method == http.MethodGet || method == http.MethodHead {
		switch path {
		case "/health",
			"/viewer/games/status",
			"/viewer/games/sessions",
			"/viewer/games/events",
			"/viewer/games/observer":
			return true
		default:
			return strings.HasPrefix(path, "/viewer/games/observer-api/")
		}
	}
	if method != http.MethodPost {
		return false
	}
	if path == "/viewer/surface-presence" {
		return true
	}
	if path == "/viewer/games/launch" {
		return true
	}
	return portalGamesSessionActionAllowed(path)
}

func portalGamesSessionActionAllowed(path string) bool {
	const prefix = "/viewer/games/observer-api/games/sessions/"
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(path, prefix), "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
		return false
	}
	return parts[1] == "retry" || parts[1] == "start_over"
}

func (h *handler) serveGamesObserverProxy(w http.ResponseWriter, r *http.Request) {
	if !h.cfg.modeEnabled(ModeGames) {
		http.Error(w, "mode is disabled", http.StatusForbidden)
		return
	}
	if !portalGamesEndpointAllowed(r.Method, r.URL.Path) {
		http.Error(w, "Gamesでは許可されていない操作です", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPost {
		if !sameOriginOrNonBrowser(r) {
			http.Error(w, "cross-origin controlは許可されていません", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, controlBodyLimit)
	}
	if r.URL.Path == "/viewer/games/observer" {
		setGamesObserverSecurityHeaders(w.Header())
	}
	r.Header.Set(interactionProfileHeader, interactionProfileForMode(ModeGames))
	h.proxy.ServeHTTP(w, r)
}

func (h *handler) directProxyRequest(r *http.Request) {
	originalHost := r.Host
	r.URL.Scheme = h.coreURL.Scheme
	r.URL.Host = h.coreURL.Host
	r.Host = h.coreURL.Host
	if r.Header == nil {
		r.Header = make(http.Header)
	}
	stripUntrustedIdentityHeaders(r.Header)
	if actor, ok := authenticatedActorFromContext(r.Context()); ok {
		r.Header.Set(authenticatedActorHeader, actor)
	}
	r.Header.Set("X-Forwarded-Host", originalHost)
	r.Header.Set("X-RenCrow-Client", "RenCrow_PORTAL")
}

func sameOriginOrNonBrowser(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || parsed.User != nil {
		return false
	}
	return strings.EqualFold(parsed.Host, r.Host)
}

func (h *handler) serveReadiness(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, strings.TrimRight(h.cfg.CoreURL, "/")+"/ready", nil)
	if err != nil {
		payload := map[string]any{
			"ok": false, "status": "error", "service": "rencrow-portal", "runtime": "go",
			"error_code": "PORTAL_READINESS_FAILED", "error": err.Error(),
		}
		addBuildIdentity(r, payload)
		writeJSON(w, http.StatusInternalServerError, payload)
		return
	}
	response, err := h.readiness.Do(request)
	if err != nil {
		payload := map[string]any{
			"ok": false, "status": "unavailable", "service": "rencrow-portal", "runtime": "go",
			"error_code": "PORTAL_CORE_UNAVAILABLE", "core": "unreachable",
		}
		addBuildIdentity(r, payload)
		writeJSON(w, http.StatusServiceUnavailable, payload)
		return
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		payload := map[string]any{
			"ok": false, "status": "unavailable", "service": "rencrow-portal", "runtime": "go",
			"error_code": "PORTAL_CORE_UNAVAILABLE", "core_status": response.StatusCode,
		}
		addBuildIdentity(r, payload)
		writeJSON(w, http.StatusServiceUnavailable, payload)
		return
	}
	payload := map[string]any{
		"ok": true, "status": "ready", "service": "rencrow-portal", "runtime": "go", "core": "ready",
	}
	addBuildIdentity(r, payload)
	writeJSON(w, http.StatusOK, payload)
}

func addBuildIdentity(r *http.Request, payload map[string]any) {
	if includesBuildIdentity(r) {
		payload["build"] = buildinfo.Snapshot()
	}
}

func includesBuildIdentity(r *http.Request) bool {
	if r == nil || r.URL == nil {
		return false
	}
	values, ok := r.URL.Query()["include_build"]
	return ok && len(values) == 1 && values[0] == "1"
}

func setSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data: blob:; style-src 'self'; script-src 'self'; worker-src 'self' blob:; frame-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
}

func setGamesObserverSecurityHeaders(header http.Header) {
	header.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self' https://cdn.jsdelivr.net; worker-src 'self' blob:; frame-ancestors 'self'; base-uri 'self'; form-action 'self'")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "SAMEORIGIN")
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
