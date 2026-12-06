package portal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPortalRejectsUnknownViewerMode(t *testing.T) {
	cfg := DefaultConfig()
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{
		"/?mode=unsupported",
		"/unsupported",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404", target, rec.Code)
		}
	}
}

func TestPortalHealthEndpointsExposeBuildIdentity(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ready" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/health/live", "/health/ready"} {
		for _, includeBuild := range []bool{false, true} {
			endpoint := path
			if includeBuild {
				endpoint += "?include_build=1"
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, endpoint, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d body=%s", endpoint, recorder.Code, recorder.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("GET %s returned invalid JSON: %v", endpoint, err)
			}
			build, exists := body["build"]
			if includeBuild {
				identity, ok := build.(map[string]any)
				if !ok || identity["schema_version"] != float64(1) || identity["module"] != "github.com/Nyukimin/RenCrow_PORTAL" {
					t.Fatalf("GET %s build identity = %#v", endpoint, build)
				}
			} else if exists {
				t.Fatalf("GET %s unexpectedly included build identity", endpoint)
			}
		}
	}
}

func TestPortalReadinessFailureKeepsBuildIdentityOptIn(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, includeBuild := range []bool{false, true} {
		endpoint := "/health/ready"
		if includeBuild {
			endpoint += "?include_build=1"
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, endpoint, nil))
		if recorder.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET %s status = %d body=%s", endpoint, recorder.Code, recorder.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s returned invalid JSON: %v", endpoint, err)
		}
		build, exists := body["build"]
		if includeBuild {
			identity, ok := build.(map[string]any)
			if !ok || identity["schema_version"] != float64(1) || identity["module"] != "github.com/Nyukimin/RenCrow_PORTAL" {
				t.Fatalf("GET %s build identity = %#v", endpoint, build)
			}
		} else if exists {
			t.Fatalf("GET %s unexpectedly included build identity", endpoint)
		}
	}
}

func TestPortalHealthIgnoresDuplicateBuildIdentityOptIn(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ready" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/health/live", "/health/ready"} {
		endpoint := path + "?include_build=1&include_build=1"
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, endpoint, nil))
		if recorder.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d body=%s", endpoint, recorder.Code, recorder.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s returned invalid JSON: %v", endpoint, err)
		}
		if _, exists := body["build"]; exists {
			t.Fatalf("GET %s unexpectedly included build identity for duplicate opt-in", endpoint)
		}
	}
}

func TestPortalBoardLocalFallbackIsFixedAndHiddenAcrossModes(t *testing.T) {
	handler, err := NewHandler(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}

	const boardLink = `<a id="roomBoardLink" class="room-board-link" href="http://127.0.0.1:18792/" data-board-url-configured="false" target="_blank" rel="noopener noreferrer" hidden>BOARD（この端末）</a>`
	for _, target := range []string{"/?mode=Chat", "/?mode=IdleChat", "/games"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", target, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), boardLink) {
			t.Errorf("%s should render the fixed, hidden local BOARD fallback with safe new-tab attributes", target)
		}
	}
}

func TestPortalConfiguredBoardLinkIsVisibleAcrossModes(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BoardURL = "https://macbook-pro.tailb07d8d.ts.net:8443/"
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	const boardLink = `<a id="roomBoardLink" class="room-board-link" href="https://macbook-pro.tailb07d8d.ts.net:8443/" data-board-url-configured="true" target="_blank" rel="noopener noreferrer">BOARD</a>`
	for _, target := range []string{"/?mode=Chat", "/?mode=IdleChat", "/games"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", target, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), boardLink) {
			t.Errorf("%s should render the configured BOARD URL visibly with safe new-tab attributes", target)
		}
	}
}

func TestPortalBoardLinkTemplateEscapesURLAndLabelAcrossModes(t *testing.T) {
	pageBytes, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page, err := template.New("index").Parse(string(pageBytes))
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []Mode{ModeChat, ModeIdleChat, ModeGames} {
		var rendered strings.Builder
		data := pageData{
			Mode: mode, Surface: string(mode), BoardURL: "https://board.example/?value=one&next=two",
			BoardLabel: `BOARD <unsafe>`, BoardConfigured: true,
		}
		if err := page.Execute(&rendered, data); err != nil {
			t.Fatalf("template Execute(%s) error = %v", mode, err)
		}
		body := rendered.String()
		if !strings.Contains(body, `href="https://board.example/?value=one&amp;next=two"`) || !strings.Contains(body, `>BOARD &lt;unsafe&gt;</a>`) {
			t.Errorf("%s template did not escape BOARD URL and label: %s", mode, body)
		}
		if !strings.Contains(body, `target="_blank" rel="noopener noreferrer"`) {
			t.Errorf("%s template lost safe BOARD link attributes", mode)
		}
	}
}

func TestLivingPageUsesVersionedAssetsAndConfiguredBoard(t *testing.T) {
	cfg := DefaultConfig()
	cfg.BoardURL = "https://board.example/"
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/living?person=mio&view=workplace", nil))
	if page.Code != http.StatusOK || page.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("living status = %d, Cache-Control = %q", page.Code, page.Header().Get("Cache-Control"))
	}
	if !strings.Contains(page.Body.String(), `data-board-url="https://board.example/"`) {
		t.Fatal("living page is missing configured BOARD URL")
	}
	version, err := livingAssetVersion()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"living.css", "assets/house-data.js", "sd-motion.js", "world-home.js", "hobby-motion.js", "meeting-guests.js", "scene.js", "living.js", "assets/avatar-kit.webp", "assets/avatar-muse.webp", "assets/avatar-goro.webp"} {
		assetURL := "/assets/living/" + name + "?v=" + version
		if !strings.HasSuffix(name, ".webp") && !strings.Contains(page.Body.String(), `"`+assetURL+`"`) {
			t.Errorf("living page is missing %q", assetURL)
		}
		asset := httptest.NewRecorder()
		handler.ServeHTTP(asset, httptest.NewRequest(http.MethodGet, assetURL, nil))
		if asset.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200", assetURL, asset.Code)
		}
	}
}

func TestLivingPageEnablesWorldHomeOnlyAfterExplicitConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableWorldHome = true
	portal, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	portal.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/living", nil))
	for _, marker := range []string{
		`data-world-home-enabled="true"`,
		`data-house-asset-verified="true"`,
		`data-house-sha256="602a80fee5ce300ecfd3bee8cb4b316f4b3c95a6fda207a14cc95e06aaac840e"`,
		`/assets/living/world-home.js?`,
	} {
		if !strings.Contains(rec.Body.String(), marker) {
			t.Errorf("opt-in living page is missing %q", marker)
		}
	}
}

func TestPortalServesLuminaDisplay(t *testing.T) {
	handler, err := NewHandler(DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/lumina", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/lumina status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, marker := range []string{"<title>Lumina | RenCrow</title>", "id=\"luminaCharacter\"", "/assets/lumina-assets/Lumina.png", "data-expression=\"smile\"", "/assets/other_presence.js"} {
		if !strings.Contains(body, marker) {
			t.Errorf("Lumina page is missing %q", marker)
		}
	}
}

func TestPortalServesIdleChatAsCanonicalMode(t *testing.T) {
	cfg := DefaultConfig()
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{"/", "/?mode=IdleChat", "/idlechat"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", target, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `data-mode="idlechat"`) {
			t.Fatalf("%s should render canonical IdleChat mode: %s", target, body)
		}
		if strings.Contains(body, `portal-surface-nav`) {
			t.Fatalf("%s should not render a mode selector", target)
		}
		if !strings.Contains(body, `<html lang="ja" class="portal-chat-fixed-canvas">`) {
			t.Fatalf("%s must prepare the shared fixed canvas for landscape IdleChat", target)
		}
		for _, marker := range []string{
			`id="mioPortrait" data-character="mio"`,
			`id="shiroPortrait" data-character="shiro"`,
		} {
			if !strings.Contains(body, marker) {
				t.Fatalf("%s IdleChat avatar marker %q is missing", target, marker)
			}
		}
		for _, marker := range []string{
			`id="kuroPortrait"`,
			`id="kuroAvatar"`,
			`character="kuro"`,
			`id="midoriPortrait"`,
			`id="midoriAvatar"`,
			`character="midori"`,
		} {
			if strings.Contains(body, marker) {
				t.Fatalf("%s IdleChat must not mount Kuro or Midori marker %q", target, marker)
			}
		}
		if strings.Contains(body, `data-room-switch=`) {
			t.Fatalf("%s IdleChat must not render character switch buttons", target)
		}
	}
}

func TestPortalChatRendersAIVTuberRoom(t *testing.T) {
	cfg := DefaultConfig()
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{"/?mode=Chat", "/chat"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", target, rec.Code)
		}
		body := rec.Body.String()
		for _, marker := range []string{
			`data-mode="chat"`,
			`data-surface="chat"`,
			`<html lang="ja" class="portal-chat-fixed-canvas">`,
			`class="theme-modern portal-room-mode`,
			`class="room-stream-shell"`,
			`class="room-world"`,
			`class="room-chat-portrait purupuru-avatar"`,
			`id="chatAvatar" character="shiro"`,
			`id="chat"`,
			`id="roomInput"`,
			`id="roomMioChip" type="button" data-room-switch="mio" aria-current="true"`,
			`id="roomShiroChip" type="button" data-room-switch="shiro" aria-current="false"`,
			`id="roomKuroChip" type="button" data-room-switch="kuro" aria-current="false"`,
			`id="roomMidoriChip" type="button" data-room-switch="midori" aria-current="false"`,
			`id="roomAudioBtn"`,
			`id="roomMicBtn"`,
			`id="roomAttachBtn"`,
			`id="roomAttachmentInput" type="file" multiple hidden`,
			`id="roomScreenBtn"`,
			`id="roomCameraBtn"`,
			`id="roomCameraLivePreview"`,
			`id="roomTextSizeBtn"`,
			`aria-keyshortcuts="Enter"`,
		} {
			if !strings.Contains(body, marker) {
				t.Fatalf("%s AI VTuber room marker %q is missing", target, marker)
			}
		}
		if strings.Contains(body, `class="room-icon-btn portal-send-btn"`) {
			t.Fatalf("%s Chat footer must use the established five controls, not a replacement send button", target)
		}
		if strings.Contains(body, `portal-surface-nav`) {
			t.Fatalf("%s should not render a mode selector", target)
		}
	}
}

func TestPortalChatMountsOnlyOneSwitchablePuruPuruAvatar(t *testing.T) {
	cfg := DefaultConfig()
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/chat", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, marker := range []string{
		`id="chatPortrait" data-character="shiro"`,
		`id="chatAvatar" character="shiro"`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("Chat switchable avatar marker %q is missing", marker)
		}
	}
	if got := strings.Count(body, `<purupuru-avatar `); got != 1 {
		t.Fatalf("Chat PuruPuru DOM count = %d, want 1", got)
	}
	for _, stale := range []string{`id="mioAvatar"`, `id="shiroAvatar"`, `id="kuroAvatar"`, `id="midoriAvatar"`} {
		if strings.Contains(body, stale) {
			t.Errorf("Chat must not mount legacy avatar %q", stale)
		}
	}
}

func TestPortalChatPreparesAvatarBeforeCoreConfirmationAndCommitsAfter(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	markers := []string{
		`await runtime.prepareCharacter(nextRecipient);`,
		`const confirmed = await post('/viewer/recipient-selection'`,
		`runtime.commitPreparedCharacter(nextRecipient);`,
		`setConversationState(false, nextRecipient);`,
	}
	previous := -1
	for _, marker := range markers {
		index := strings.Index(body, marker)
		if index < 0 {
			t.Fatalf("atomic Chat switch marker %q is missing", marker)
		}
		if index <= previous {
			t.Fatalf("atomic Chat switch marker %q is out of order", marker)
		}
		previous = index
	}
	if !strings.Contains(body, `runtime.discardPreparedCharacter();`) {
		t.Fatal("Chat switch failure must discard the pending avatar")
	}
}

func TestPortalChatInitialRecipientIsAppliedBeforeCustomElementUpgrade(t *testing.T) {
	page, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	body := string(page)
	portalIndex := strings.Index(body, `<script src="/assets/portal.js" defer></script>`)
	hostIndex := strings.Index(body, `<script src="/assets/purupuru/runtime-host.js" defer></script>`)
	if portalIndex < 0 || hostIndex < 0 || portalIndex >= hostIndex {
		t.Fatal("portal.js must set the stored Chat recipient before runtime-host upgrades purupuru-avatar")
	}
}

func TestPuruPuruHostPreparesOffstageRuntimeWithoutSchedulingIt(t *testing.T) {
	host, err := webFiles.ReadFile("web/purupuru/runtime-host.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(host)
	for _, marker := range []string{
		`async prepareCharacter(character)`,
		`register: false`,
		`commitPreparedCharacter(character)`,
		`discardPreparedCharacter()`,
		`instances.add(pending.runtime);`,
		`instances.delete(currentRuntime);`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("offstage avatar preparation marker %q is missing", marker)
		}
	}
}

func TestPortalChatSupportsTextSizingAndIMESafeSubmit(t *testing.T) {
	page, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(page) + string(script) + string(stylesheet)
	for _, marker := range []string{
		`placeholder="メッセージを入力...（Enterで送信、Shift+Enterで改行）"`,
		`aria-keyshortcuts="Enter"`,
		`const chatTextSizeStorageKey = 'rencrow.portal.chatTextSize';`,
		`const chatTextSizeOrder = Object.freeze(['small', 'medium', 'large']);`,
		`body.dataset.chatTextSize = size;`,
		`event.isComposing || event.keyCode === 229`,
		`event.shiftKey || event.ctrlKey || event.altKey || event.metaKey`,
		`data-chat-text-size="small"`,
		`data-chat-text-size="medium"`,
		`data-chat-text-size="large"`,
		`font-size:var(--room-message-font-size) !important;`,
	} {
		if !strings.Contains(content, marker) {
			t.Errorf("Chat input and text sizing marker %q is missing", marker)
		}
	}
	if strings.Contains(string(script), `!event.ctrlKey ||`) {
		t.Error("Chat submit must not require Ctrl+Enter")
	}
}

func TestPortalChatUsesSeparateLandscapeAndPortraitProfiles(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(script) + string(stylesheet)
	for _, marker := range []string{
		`landscape: Object.freeze({`,
		`physicalWidth: 1920,`,
		`physicalHeight: 1080,`,
		`logicalWidth: 1920,`,
		`logicalHeight: 1080,`,
		`portrait: Object.freeze({`,
		`physicalWidth: 1179,`,
		`physicalHeight: 2556,`,
		`logicalWidth: 393,`,
		`logicalHeight: 852,`,
		`function resolveViewportProfile(viewport)`,
		`return viewport.width >= viewport.height ? viewportProfiles.landscape : viewportProfiles.portrait;`,
		`body.dataset.viewportProfile = profile.id;`,
		`const scale = Math.min(viewport.width / profile.logicalWidth, viewport.height / profile.logicalHeight);`,
		`window.addEventListener('resize', scheduleChatViewportSync, {passive: true});`,
		`document.documentElement.classList.add('portal-chat-fixed-canvas');`,
		`return mode === 'chat' || (mode === 'idlechat' && profile.id === 'landscape');`,
		`document.documentElement.classList.toggle('portal-chat-fixed-canvas', fixedCanvas);`,
		`html.portal-chat-fixed-canvas.portal-chat-landscape > body.room-mode.room-stage.room-chat-mode[data-mode="chat"]`,
		`width:1920px;`,
		`height:1080px;`,
		`html.portal-chat-fixed-canvas.portal-chat-portrait > body.room-mode.room-stage.room-chat-mode[data-mode="chat"]`,
		`width:393px;`,
		`height:852px;`,
		`transform:scale(var(--chat-canvas-scale));`,
	} {
		if !strings.Contains(content, marker) {
			t.Errorf("Chat viewport profile marker %q is missing", marker)
		}
	}
}

func TestPortalChatKeepsConversationViewportPosition(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		`const chatAutoFollowThreshold = 24;`,
		`const chatScrollState = {`,
		`function isChatAtBottom()`,
		`chat.addEventListener('scroll', updateChatScrollFollow, {passive: true});`,
		`function initializeChatScroll()`,
		`initializeChatScroll();`,
		`function maintainChatScroll()`,
		`if (!chat || !chatScrollState.following) return;`,
		`maintainChatScroll();`,
	} {
		if !strings.Contains(string(script), marker) {
			t.Errorf("Chat conversation scroll marker %q is missing", marker)
		}
	}
}

func TestPortalChatUsesCompactConversationSpacing(t *testing.T) {
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(stylesheet)
	for _, marker := range []string{
		`html.portal-chat-fixed-canvas > body.room-mode.room-stage.room-chat-mode[data-mode="chat"] #chat.chat-conversation{`,
		`gap:4px;`,
		`#chat.chat-conversation .msg{`,
		`margin-bottom:0;`,
	} {
		if !strings.Contains(content, marker) {
			t.Errorf("Chat compact spacing marker %q is missing", marker)
		}
	}
}

func TestPortalChatShowsClockInPortraitHeader(t *testing.T) {
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(stylesheet)
	for _, marker := range []string{
		`html.portal-chat-fixed-canvas.portal-chat-portrait > body.room-mode.room-stage.room-chat-mode[data-mode="chat"] .room-datetime-panel{`,
		`display:flex;`,
		`left:10.22px;`,
		`top:80.68px;`,
		`width:168px;`,
		`font-size:11.25px !important;`,
		`transform:scaleX(.61);`,
	} {
		if !strings.Contains(content, marker) {
			t.Errorf("Portrait Chat clock marker %q is missing", marker)
		}
	}
}

func TestPortalChatUsesCenteredDoubleSizePortraitAvatar(t *testing.T) {
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(stylesheet)
	for _, marker := range []string{
		`--room-p-avatar-offset-x:clamp(88px,25vw,108px);`,
		`--room-p-avatar-top-offset:clamp(192px,24dvh,216px);`,
		`html:not(.portal-chat-fixed-canvas) body.room-mode.room-stage.room-chat-mode #chatPortrait{`,
		`left:calc(50% + var(--room-p-avatar-offset-x, 0px)) !important;`,
		`top:calc(var(--room-p-stage-top) - var(--room-p-avatar-top-offset)) !important;`,
		`width:144vw !important;`,
		`height:88dvh !important;`,
		`transform:translateX(-50%);`,
		`html.portal-chat-fixed-canvas.portal-chat-portrait > body.room-mode.room-stage.room-chat-mode[data-mode="chat"] #chatPortrait{`,
	} {
		if !strings.Contains(content, marker) {
			t.Errorf("Portrait Chat avatar layout marker %q is missing", marker)
		}
	}
}

func TestPortalGamesRendersAgentOwnedGameDesk(t *testing.T) {
	cfg := DefaultConfig()
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/games", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, marker := range []string{
		`data-mode="games"`,
		`data-surface="games"`,
		`id="mioAvatar" character="mio"`,
		`id="shiroAvatar" character="shiro"`,
		`id="kuroAvatar" character="kuro"`,
		`id="midoriAvatar" character="midori"`,
		`id="gamesCatalog"`,
		`data-game-id="nethack"`,
		`data-game-id="survival_garden"`,
		`data-game-id="territory_commander"`,
		`data-game-id="herzog_zwei"`,
		`id="gamesLaunchForm"`,
		`id="gamesAgentSelect"`,
		`id="gamesObserverFrame"`,
		`id="gamesAgentOverlay"`,
		`Agentが操作します`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("Games marker %q is missing", marker)
		}
	}
	if strings.Contains(body, `data-game-id="falling_blocks"`) {
		t.Fatal("Games catalog must not render the obsolete Falling Blocks placeholder")
	}
	if strings.Contains(body, `portal-surface-nav`) {
		t.Fatal("Games should not render a mode selector")
	}
	if strings.Contains(body, `portal-chat-fixed-canvas`) {
		t.Fatal("Games must not enable the fixed Chat canvas")
	}
}

func TestPortalChatSwitcherUsesConfirmedCoreState(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`setChip('roomMioChip', !isIdle && selectedRecipient === 'mio');`,
		`setChip('roomShiroChip', !isIdle && selectedRecipient === 'shiro');`,
		`setChip('roomKuroChip', !isIdle && selectedRecipient === 'kuro');`,
		`setChip('roomMidoriChip', !isIdle && selectedRecipient === 'midori');`,
		`const nextRecipient = normalizeActor(partner) || selectedPartner;`,
		`setModeSwitcherBusy(true);`,
		`const confirmed = await post('/viewer/recipient-selection'`,
		`setModeSwitcherBusy(false);`,
	} {
		if !strings.Contains(body, marker) {
			t.Fatalf("Chat switcher contract marker %q is missing", marker)
		}
	}
}

func TestPortalChatAgentSwitchDoesNotDependOnIdleChatRuntime(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`const confirmed = await post('/viewer/recipient-selection', {viewer_client_id: viewerClientID, recipient: nextRecipient});`,
		`if (normalizeActor(confirmed.recipient) !== nextRecipient) throw new Error('CORE recipient selection mismatch');`,
		`if (mode === 'idlechat') {`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("independent Chat switch contract marker %q is missing", marker)
		}
	}
}

func TestPortalKeepsFourPuruPuruAvatarInstancesForGames(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	markup, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	js := string(script)
	css := string(stylesheet)
	html := string(markup)
	for _, required := range []string{
		`id="mioAvatar" character="mio"`,
		`id="shiroAvatar" character="shiro"`,
		`id="kuroAvatar" character="kuro"`,
		`id="midoriAvatar" character="midori"`,
		`/assets/purupuru/runtime-app.js`,
		`/assets/purupuru/runtime-host.js`,
		`['mio', 'shiro', 'kuro', 'midori'].includes(actor)`,
		`runtime.setInput(input)`,
		`getFloatTimeDomainData`,
	} {
		if !strings.Contains(js+css+html, required) {
			t.Errorf("multi-avatar contract marker %q is missing", required)
		}
	}
}

func TestPortalAvatarLayoutUsesSingleChatAndMioShiroIdlePair(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(script) + string(stylesheet)
	for _, required := range []string{
		`if (!roomSurface) return;`,
		`body.classList.toggle('room-idlechat-mode', isIdle);`,
		`body.classList.toggle('room-chat-mode', !isIdle);`,
		`setConversationState(false, selectedRecipient);`,
		`body.room-mode.room-stage.room-chat-mode #chatPortrait{`,
		`body.room-mode.room-stage.room-idlechat-mode #mioPortrait,`,
		`body.room-mode.room-stage.room-idlechat-mode #shiroPortrait{`,
	} {
		if !strings.Contains(content, required) {
			t.Errorf("Chat/IdleChat avatar layout marker %q is missing", required)
		}
	}
}

func TestPortalIdleChatUsesChatSizedQuarterPositionedAvatarPair(t *testing.T) {
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(stylesheet)
	for _, required := range []string{
		`body.room-mode.room-stage.room-idlechat-mode .room-partner-indicator{`,
		`display:none !important;`,
		`width:min(39.583333vw,70.37037vh);`,
		`height:min(32.625vw,58vh);`,
		`body.room-mode.room-stage.room-idlechat-mode #mioPortrait{left:25%;`,
		`body.room-mode.room-stage.room-idlechat-mode #shiroPortrait{left:75%;`,
		`transform:translateX(-37.1875%);`,
		`transform:translateX(-37.421875%);`,
		`width:min(144vw,66.422535dvh) !important;`,
		`--room-idlechat-avatar-height:min(190.778626vw,88dvh);`,
	} {
		if !strings.Contains(content, required) {
			t.Errorf("IdleChat two-character layout marker %q is missing", required)
		}
	}
}

func TestPortalIdleChatRaisesShiroTwentyPointsInBothOrientations(t *testing.T) {
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(stylesheet)
	for _, required := range []string{
		`--room-idlechat-shiro-top:calc(8.5vh - 20pt);`,
		`--room-idlechat-shiro-top:calc(-10.622066dvh - 20pt);`,
	} {
		if !strings.Contains(content, required) {
			t.Errorf("IdleChat Shiro Y offset marker %q is missing", required)
		}
	}
}

func TestPortalIdleChatTranscriptStartsAtShiroVisibleBottom(t *testing.T) {
	stylesheet, err := webFiles.ReadFile("web/portal.css")
	if err != nil {
		t.Fatal(err)
	}
	content := string(stylesheet)
	for _, required := range []string{
		`--room-idlechat-shiro-top:calc(8.5vh - 20pt);`,
		`--room-idlechat-shiro-visible-bottom-offset:calc(min(16.3125vw,29vh) + min(8.504232vw,15.118634vh));`,
		`top:calc(var(--room-idlechat-shiro-top) + var(--room-idlechat-shiro-visible-bottom-offset)) !important;`,
		`--room-idlechat-shiro-top:calc(-10.622066dvh - 20pt);`,
		`--room-idlechat-shiro-visible-bottom-offset:calc(min(95.389313vw,44dvh) + min(30.9375vw,14.270466dvh));`,
	} {
		if !strings.Contains(content, required) {
			t.Errorf("IdleChat transcript alignment marker %q is missing", required)
		}
	}
}

func TestPuruPuruRendererAssetsRemainNonFrameable(t *testing.T) {
	cfg := DefaultConfig()
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	renderer := httptest.NewRecorder()
	handler.ServeHTTP(renderer, httptest.NewRequest(http.MethodGet, "/assets/purupuru/runtime-app.js", nil))
	if renderer.Code != http.StatusOK {
		t.Fatalf("renderer status = %d", renderer.Code)
	}
	if got := renderer.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("renderer X-Frame-Options = %q", got)
	}
	if got := renderer.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("renderer assets must remain non-frameable: %q", got)
	}

	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/?mode=Chat", nil))
	if got := page.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Fatalf("portal page X-Frame-Options = %q", got)
	}
	if got := page.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("portal page CSP must remain non-frameable: %q", got)
	}
}

func TestPortalLipSyncUsesTTSAudioAmplitude(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, required := range []string{
		`createMediaElementSource(audio)`,
		`getFloatTimeDomainData(ttsControl.meterBuffer)`,
		`Math.sqrt(sum / ttsControl.meterBuffer.length)`,
		`setAvatarInput(ttsControl.speakingActor, {voiceRaw: Math.min(2, rms)})`,
	} {
		if !strings.Contains(body, required) {
			t.Errorf("audio-driven lip sync marker %q is missing", required)
		}
	}
	for _, forbidden := range []string{
		`String(spokenText || '').length`,
		`const pattern = [0.2, 0.64`,
		`contentWindow.postMessage`,
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("synthetic/iframe lip sync marker %q must not remain", forbidden)
		}
	}
}

func TestPortalViewerSendPayloadSnapshotsAudioOutputIntent(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, required := range []string{
		`audio_output: ttsControl.enabled ? 'requested' : 'disabled',`,
		`if (presence) fields.presence = presence;`,
		`fields.audio_output = 'disabled';`,
		`fields.protocol_version = 2;`,
		`if (!attachments.length) return fields;`,
		`Object.entries(fields).forEach(([name, value]) => form.append(name, name === 'presence' ? JSON.stringify(value) : value));`,
		`attachments.forEach((file) => form.append('attachments', file, file.name));`,
	} {
		if !strings.Contains(body, required) {
			t.Errorf("Viewer send audio output contract marker %q is missing", required)
		}
	}
}

func TestPortalChatTTSSpeakerUsesCoreCharacterID(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	const speakerResolution = `payload.character_id || payload.characterId || payload.actor || payload.speaker || payload.from || event.from`
	if !strings.Contains(body, speakerResolution) {
		t.Fatalf("TTS speaker must prefer CORE character_id: %q", speakerResolution)
	}
	if strings.Index(body, "payload.character_id") > strings.Index(body, "payload.actor") {
		t.Fatal("TTS speaker must not prefer a legacy actor field over CORE character_id")
	}
	for _, actor := range []string{"mio", "shiro", "kuro", "midori"} {
		if !strings.Contains(body, actor+`: '`+actor+`Avatar'`) {
			t.Errorf("avatar runtime for %s is missing", actor)
		}
	}
}

func TestPortalRendersOnlyPublicAgentConversationEvents(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`? ['message.received', 'conversation.user_message', 'agent.response', 'turn.error', 'turn_error', 'agent.acknowledge', 'agent.progress']`,
		`: ['idlechat.message'];`,
		`if (!content || !allowedTypes.includes(type)) return false;`,
		`if (kind) return Boolean(publicResponseKind(event));`,
		`const allowedKinds = ['reply', 'delegation_notice', 'readback', 'report_reply', 'clarification_prompt', 'handoff_error', 'turn_error'];`,
		`if (!allowedKinds.includes(kind) || visibility !== 'public') return '';`,
		`if (type === 'agent.progress')`,
		`if (type === 'agent.acknowledge') return from === 'shiro' && to === 'mio';`,
		`return ` + "`message:${messageID}`",
	} {
		if !strings.Contains(body, marker) {
			t.Fatalf("public conversation marker %q is missing", marker)
		}
	}
	for _, forbidden := range []string{
		`['message.received', 'agent.response', 'idlechat.message'].includes(type)`,
		`agent.thinking`,
		`post('/viewer/idlechat/start')`,
		`post('/viewer/idlechat/stop')`,
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("Chat/IdleChat separation marker %q must not remain", forbidden)
		}
	}
	for _, forbidden := range []string{
		`text === 'chatworker'`,
		`text === 'heavy'`,
		`text === 'wild'`,
		`/^coder[1-4]$/.test(text)`,
		`coder_loop: {label:`,
	} {
		if strings.Contains(body, forbidden) {
			t.Fatalf("internal execution alias marker %q must not remain", forbidden)
		}
	}
}

func TestPortalScriptReportsVisibleSurfaceAndFiltersIdleChatTTS(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`fetch(api('/viewer/surface-presence')`,
		`action: 'register',`,
		`if (action === 'claim' && !await registerSurfacePresence(generation)) return null;`,
		`protocol_version: 2,`,
		`runtime_epoch: state.runtimeEpoch,`,
		`registration_receipt: state.registrationReceipt,`,
		`surface: mode,`,
		`update_seq: updateSeq,`,
		`if (action === 'heartbeat' || action === 'release') request.claim_seq = state.claimSeq;`,
		`if (action === 'claim') state.claimSeq = updateSeq;`,
		`const ready = surfaceClaimConfirmed && (mode === 'idlechat'`,
		`surfaceHeartbeat = window.setInterval(() => {`,
		`}, 10000);`,
		`document.addEventListener('visibilitychange'`,
		`window.addEventListener('pagehide', releaseSurfaceOnPageHide);`,
		`String(response.effective_mode || '').toLowerCase() === 'chat' || response.playback_state === 'blocked'`,
		`eventChannel === 'idlechat' || eventSession.startsWith('idle-')`,
		`if ((mode === 'chat' && isIdleChatTTS) || (mode === 'idlechat' && !isIdleChatTTS)) return;`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("surface lifecycle marker %q is missing", marker)
		}
	}
}

func TestPortalRejectsUnknownAPIMode(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/unsupported/viewer/events", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unsupported API status = %d, want 403", rec.Code)
	}
	if calls.Load() != 0 {
		t.Fatalf("unsupported API reached CORE: calls=%d", calls.Load())
	}
}

func TestPortalIdleChatAllowsReadAndRejectsWrite(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/viewer/events" {
			t.Fatalf("core path = %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, "data: {}\n\n")
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	readReq := httptest.NewRequest(http.MethodGet, "/api/idlechat/viewer/events", nil)
	readRec := httptest.NewRecorder()
	handler.ServeHTTP(readRec, readReq)
	if readRec.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("read status=%d calls=%d", readRec.Code, calls.Load())
	}

	writeReq := httptest.NewRequest(http.MethodPost, "/api/idlechat/viewer/send", strings.NewReader(`{"message":"hello"}`))
	writeRec := httptest.NewRecorder()
	handler.ServeHTTP(writeRec, writeReq)
	if writeRec.Code != http.StatusForbidden {
		t.Fatalf("IdleChat write status = %d, want 403", writeRec.Code)
	}
	if calls.Load() != 1 {
		t.Fatalf("blocked write reached core: calls=%d", calls.Load())
	}
}

func TestPortalChatAllowsOnlyExplicitOperationEndpoints(t *testing.T) {
	var gotPath string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	sendReq := httptest.NewRequest(http.MethodPost, "/api/chat/viewer/send", strings.NewReader(`{"message":"hello","to":"mio"}`))
	sendReq.Header.Set("Origin", "http://example.com")
	sendRec := httptest.NewRecorder()
	handler.ServeHTTP(sendRec, sendReq)
	if sendRec.Code != http.StatusAccepted || gotPath != "/viewer/send" {
		t.Fatalf("send status=%d path=%q", sendRec.Code, gotPath)
	}

	debugReq := httptest.NewRequest(http.MethodGet, "/api/chat/viewer/debug/system", nil)
	debugRec := httptest.NewRecorder()
	handler.ServeHTTP(debugRec, debugReq)
	if debugRec.Code != http.StatusForbidden {
		t.Fatalf("debug status = %d, want 403", debugRec.Code)
	}
}

func TestPortalChatProxiesEachPublicRecipientUnchanged(t *testing.T) {
	var gotPath, gotBody string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read proxied request: %v", err)
		}
		gotBody = string(body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, recipient := range []string{"mio", "shiro", "kuro", "midori"} {
		t.Run(recipient, func(t *testing.T) {
			payload := `{"message":"hello","to":"` + recipient + `"}`
			req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/chat/viewer/send", strings.NewReader(payload))
			req.Header.Set("Origin", "http://portal.example")
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("status = %d, want 202 body=%s", rec.Code, rec.Body.String())
			}
			if gotPath != "/viewer/send" {
				t.Fatalf("CORE path = %q, want /viewer/send", gotPath)
			}
			if gotBody != payload {
				t.Fatalf("proxied body = %q, want %q", gotBody, payload)
			}
		})
	}
}

func TestPortalChatProxiesCoreSizedMultipartSTTChatInput(t *testing.T) {
	var gotPath, gotClient, gotProfile string
	var received int64
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotClient = r.Header.Get("X-RenCrow-Client")
		gotProfile = r.Header.Get("X-RenCrow-Interaction-Profile")
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			t.Fatalf("read proxied multipart body: %v", err)
		}
		received = n
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	body := strings.NewReader(strings.Repeat("x", 3<<20))
	req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/chat/stt/chat-input", body)
	req.Header.Set("Origin", "http://portal.example")
	req.Header.Set("Content-Type", "multipart/form-data; boundary=portal-test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", rec.Code, rec.Body.String())
	}
	if gotPath != "/stt/chat-input" || gotClient != "RenCrow_PORTAL" || gotProfile != "portal-chat" {
		t.Fatalf("path=%q client=%q profile=%q", gotPath, gotClient, gotProfile)
	}
	if received != 3<<20 {
		t.Fatalf("CORE received %d bytes, want %d", received, 3<<20)
	}
}

func TestPortalProxyAddsTrustedOperationSourceProfileAndClientIP(t *testing.T) {
	var gotClient, gotProfile, gotForwardedFor, gotUserAgent string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotClient = r.Header.Get("X-RenCrow-Client")
		gotProfile = r.Header.Get("X-RenCrow-Interaction-Profile")
		gotForwardedFor = r.Header.Get("X-Forwarded-For")
		gotUserAgent = r.Header.Get("User-Agent")
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/chat/viewer/send", strings.NewReader(`{"message":"hello","to":"mio"}`))
	req.RemoteAddr = "203.0.113.42:4567"
	req.Header.Set("Origin", "http://portal.example")
	req.Header.Set("User-Agent", "Mozilla/5.0 test-browser")
	req.Header.Set("X-RenCrow-Client", "spoofed-client")
	req.Header.Set("X-RenCrow-Interaction-Profile", "spoofed-profile")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 body=%s", rec.Code, rec.Body.String())
	}
	if gotClient != "RenCrow_PORTAL" {
		t.Fatalf("X-RenCrow-Client = %q, want RenCrow_PORTAL", gotClient)
	}
	if gotProfile != "portal-chat" {
		t.Fatalf("X-RenCrow-Interaction-Profile = %q, want portal-chat", gotProfile)
	}
	if !strings.Contains(gotForwardedFor, "203.0.113.42") {
		t.Fatalf("X-Forwarded-For = %q, want source IP", gotForwardedFor)
	}
	if gotUserAgent != "Mozilla/5.0 test-browser" {
		t.Fatalf("User-Agent = %q", gotUserAgent)
	}
}

func TestWorldPOCIsDisabledByDefault(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	if cfg.EnableWorldPOC {
		t.Fatal("World PoC must be disabled by default")
	}
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{
		"/world-poc",
		"/world-poc.js",
		"/world-poc.css",
		"/assets/world-poc.html",
		"/assets/world-poc.js",
		"/assets/./world-poc.js",
		"/api/world-poc",
		"/api/world-poc/viewer/world/snapshot",
		"/api/world-poc/viewer/world/stream",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", target, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("disabled World PoC reached CORE: calls=%d", calls.Load())
	}
}

func TestLoadConfigEnablesWorldPOCOnlyWhenRequested(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portal.json")
	data := []byte(`{"enable_world_poc":true}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.EnableWorldPOC {
		t.Fatal("enable_world_poc=true was not loaded")
	}
}

func TestWorldPOCUsesReadOnlyCoreProxyProfile(t *testing.T) {
	var calls atomic.Int32
	var gotPath, gotQuery, gotProfile, gotClient string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotProfile = r.Header.Get(interactionProfileHeader)
		gotClient = r.Header.Get("X-RenCrow-Client")
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/viewer/world/stream" {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: caught_up\ndata: {\"schema_version\":\"r04.mock.v1\",\"source\":\"mock\",\"world_id\":\"r04-house\",\"world_revision\":1}\n\n")
			return
		}
		_, _ = io.WriteString(w, `{"schema_version":"r04.mock.v1","world_revision":1}`)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.EnableWorldPOC = true
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		path  string
		core  string
		query string
	}{
		{path: "/api/world-poc/viewer/world/snapshot", core: "/viewer/world/snapshot"},
		{path: "/api/world-poc/viewer/world/stream", core: "/viewer/world/stream", query: "after_revision=0"},
		{path: "/api/world-poc/viewer/world/stream", core: "/viewer/world/stream", query: "after_revision=18446744073709551615"},
	} {
		target := test.path
		if test.query != "" {
			target += "?" + test.query
		}
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set(interactionProfileHeader, "spoofed-profile")
		req.Header.Set("X-RenCrow-Client", "spoofed-client")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200: %s", test.path, rec.Code, rec.Body.String())
		}
		if gotPath != test.core || gotQuery != test.query || gotProfile != "portal-world-poc" || gotClient != "RenCrow_PORTAL" {
			t.Fatalf("CORE path=%q query=%q profile=%q client=%q", gotPath, gotQuery, gotProfile, gotClient)
		}
	}

	for _, test := range []struct {
		method string
		path   string
		want   int
	}{
		{method: http.MethodGet, path: "/api/world-poc", want: http.StatusNotFound},
		{method: http.MethodPost, path: "/api/world-poc/viewer/world/snapshot", want: http.StatusMethodNotAllowed},
		{method: http.MethodHead, path: "/api/world-poc/viewer/world/stream", want: http.StatusMethodNotAllowed},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/snapshot?unused=1", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/stream", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/stream?after_revision=%2B0", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/stream?after_revision=00", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/stream?after_revision=-1", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/stream?after_revision=1&after_revision=2", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/stream?after_revision=1&unused=1", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/world-poc/viewer/world/unknown", want: http.StatusNotFound},
		{method: http.MethodPost, path: "/api/world-poc/viewer/world/unknown", want: http.StatusNotFound},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(test.method, test.path, nil))
		if rec.Code != test.want {
			t.Errorf("%s %s status = %d, want %d", test.method, test.path, rec.Code, test.want)
		}
	}
	if calls.Load() != 3 {
		t.Fatalf("rejected World PoC requests reached CORE: calls=%d, want 3", calls.Load())
	}
}

func TestLivingHeartbeatRelayUsesExactAuthorizedBoundedProjection(t *testing.T) {
	var calls atomic.Int32
	var gotMethod, gotPath, gotQuery, gotClient string
	var gotHeaders http.Header
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotMethod, gotPath, gotQuery = r.Method, r.URL.Path, r.URL.RawQuery
		gotClient, gotHeaders = r.Header.Get("X-RenCrow-Client"), r.Header.Clone()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"observed_at":"2026-11-14T01:02:03+09:00","agents":[{"actor_id":"mio","state":"running","activity_kind":"board","title":"Desk support","task_id":"private-task"},{"actor_id":"shiro","state":"running","activity_kind":"private","title":"Private slot"},{"actor_id":"kuro","state":"waiting","routine_availability":"available","ongoing_activity":"moving_home"},{"actor_id":"midori","state":"checking"},{"actor_id":"aka","state":"stopping","activity_kind":"private","title":"Stopping private slot"},{"actor_id":"ao","state":"waiting","routine_availability":"disabled"},{"actor_id":"kin","state":"waiting","routine_availability":"unavailable"},{"actor_id":"gin","state":"running","activity_kind":"routine","routine_availability":"available","ongoing_activity":"moving_home","title":"Routine title"}],"token":"private-token"}`)
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeTailscaleServe
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	unauthenticated := httptest.NewRecorder()
	handler.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/living/heartbeat", nil))
	if unauthenticated.Code != http.StatusUnauthorized || calls.Load() != 0 {
		t.Fatalf("unauthenticated status=%d CORE calls=%d, want 401 and no CORE request", unauthenticated.Code, calls.Load())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/living/heartbeat", nil)
	req.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
	req.Header.Set("Authorization", "Bearer browser-secret")
	req.Header.Set("Cookie", "portal-session=browser-secret")
	req.Header.Set("X-Forwarded-Host", "attacker.example")
	req.Header.Set("X-Forwarded-For", "192.0.2.10")
	req.Header.Set("X-RenCrow-Client", "spoofed-client")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated heartbeat status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/json; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("heartbeat response headers = %#v", rec.Header())
	}
	if gotMethod != http.MethodGet || gotPath != "/viewer/living/heartbeat" || gotQuery != "" || gotClient != "RenCrow_PORTAL" {
		t.Fatalf("CORE request method=%q path=%q query=%q client=%q", gotMethod, gotPath, gotQuery, gotClient)
	}
	if gotHeaders.Get(interactionProfileHeader) != "portal-living" {
		t.Fatal("CORE request did not use the LIVING interaction profile")
	}
	for _, name := range []string{"Authorization", "Cookie", "X-Forwarded-Host", "X-Forwarded-For", authenticatedActorHeader} {
		if value := gotHeaders.Get(name); value != "" {
			t.Errorf("browser/auth identity header %s reached CORE: %q", name, value)
		}
	}
	var projected livingHeartbeatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &projected); err != nil {
		t.Fatalf("heartbeat response is not JSON: %v", err)
	}
	if projected.ObservedAt != "2026-11-13T16:02:03Z" || len(projected.Agents) != 8 {
		t.Fatalf("projected heartbeat = %#v", projected)
	}
	agents := make(map[string]livingHeartbeatAgent, len(projected.Agents))
	for _, agent := range projected.Agents {
		agents[agent.ActorID] = agent
	}
	if agent := agents["mio"]; agent.State != "running" || agent.ActivityKind == nil || *agent.ActivityKind != "board" || agent.Title != nil {
		t.Fatalf("board agent projection = %#v", agent)
	}
	if agent := agents["shiro"]; agent.Title == nil || *agent.Title != "Private slot" {
		t.Fatalf("private running title projection = %#v", agent)
	}
	if agent := agents["aka"]; agent.State != "stopping" || agent.Title == nil || *agent.Title != "Stopping private slot" {
		t.Fatalf("private stopping title projection = %#v", agent)
	}
	if agent := agents["gin"]; agent.ActivityKind == nil || *agent.ActivityKind != "routine" || agent.Title != nil || agent.RoutineAvailability == nil || *agent.RoutineAvailability != "available" || agent.OngoingActivity == nil || *agent.OngoingActivity != "moving_home" {
		t.Fatalf("routine projection = %#v", agent)
	}
	if agent := agents["mio"]; agent.RoutineAvailability != nil || agent.OngoingActivity != nil {
		t.Fatalf("active agent must not receive waiting-only activity: %#v", agent)
	}
	if agent := agents["kuro"]; agent.RoutineAvailability == nil || *agent.RoutineAvailability != "available" || agent.OngoingActivity == nil || *agent.OngoingActivity != "moving_home" {
		t.Fatalf("waiting move projection = %#v", agent)
	}
	if agent := agents["ao"]; agent.RoutineAvailability == nil || *agent.RoutineAvailability != "disabled" || agent.OngoingActivity != nil {
		t.Fatalf("disabled availability projection = %#v", agent)
	}
	for _, forbidden := range []string{"private-task", "private-token", "task_id", "token"} {
		if strings.Contains(rec.Body.String(), forbidden) {
			t.Errorf("unapproved CORE field %q escaped projection: %s", forbidden, rec.Body.String())
		}
	}

	for _, test := range []struct {
		method string
		path   string
		want   int
	}{
		{method: http.MethodPost, path: "/api/living/heartbeat", want: http.StatusMethodNotAllowed},
		{method: http.MethodGet, path: "/api/living/heartbeat?scope=all", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/living/heartbeat?", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/living/%68eartbeat", want: http.StatusBadRequest},
		{method: http.MethodGet, path: "/api/living/heartbeat/extra", want: http.StatusNotFound},
		{method: http.MethodGet, path: "/viewer/living/heartbeat", want: http.StatusNotFound},
	} {
		rejected := httptest.NewRecorder()
		req := httptest.NewRequest(test.method, test.path, nil)
		req.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
		handler.ServeHTTP(rejected, req)
		if rejected.Code != test.want {
			t.Errorf("%s %s status=%d, want %d", test.method, test.path, rejected.Code, test.want)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("non-exact or unauthenticated requests reached CORE: calls=%d, want 1", calls.Load())
	}
}

func livingHeartbeatSeatedRestFixture() []byte {
	return []byte(`{"observed_at":"2026-11-14T01:02:03Z","agents":[{"actor_id":"mio","state":"waiting","routine_availability":"available","ongoing_activity":"sofa_reading"},{"actor_id":"shiro","state":"waiting","activity_kind":"routine","routine_availability":"available","ongoing_activity":"sofa_chat"},{"actor_id":"kuro","state":"running","activity_kind":"routine","routine_availability":"available","ongoing_activity":"dining_tea"},{"actor_id":"midori","state":"running","activity_kind":"routine","routine_availability":"available","ongoing_activity":"dining_tea_chat"},{"actor_id":"aka","state":"running","activity_kind":"game","game_id":"nethack"},{"actor_id":"ao","state":"running","activity_kind":"private","title":"Private slot"},{"actor_id":"kin","state":"checking","activity_kind":"board"},{"actor_id":"gin","state":"waiting"}]}`)
}

func TestLivingHeartbeatProjectionAcceptsSeatedRestActivities(t *testing.T) {
	projected, err := projectLivingHeartbeat(livingHeartbeatSeatedRestFixture())
	if err != nil {
		t.Fatalf("seated-rest activities rejected: %v", err)
	}
	if len(projected.Agents) != 8 {
		t.Fatalf("projected %d actors, want 8", len(projected.Agents))
	}
	agents := make(map[string]livingHeartbeatAgent, len(projected.Agents))
	for _, agent := range projected.Agents {
		agents[agent.ActorID] = agent
	}
	for actorID, activity := range map[string]string{
		"mio": "sofa_reading", "shiro": "sofa_chat", "kuro": "dining_tea", "midori": "dining_tea_chat",
	} {
		agent := agents[actorID]
		if agent.OngoingActivity == nil || *agent.OngoingActivity != activity {
			t.Errorf("%s ongoing_activity = %v, want %q", actorID, agent.OngoingActivity, activity)
		}
	}
	if got := string(agents["aka"].GameID); got != `"nethack"` {
		t.Errorf("game_id projection = %s, want nethack", got)
	}
	if agents["ao"].Title == nil || *agents["ao"].Title != "Private slot" {
		t.Errorf("unrelated private actor projection = %#v", agents["ao"])
	}
	if agents["kin"].ActivityKind == nil || *agents["kin"].ActivityKind != "board" || agents["gin"].State != "waiting" {
		t.Errorf("unrelated actor projections changed: kin=%#v gin=%#v", agents["kin"], agents["gin"])
	}

	unknown := strings.Replace(string(livingHeartbeatSeatedRestFixture()), `"dining_tea_chat"`, `"unknown_rest"`, 1)
	if _, err := projectLivingHeartbeat([]byte(unknown)); err == nil {
		t.Fatal("unknown ongoing_activity was accepted")
	}
}

func TestLivingHeartbeatProjectionAcceptsCanonicalRunningRestAndSleep(t *testing.T) {
	body := string(livingHeartbeatSeatedRestFixture())
	body = strings.Replace(body,
		`"actor_id":"mio","state":"waiting","routine_availability":"available","ongoing_activity":"sofa_reading"`,
		`"actor_id":"mio","state":"running","activity_kind":"routine","routine_availability":"available","ongoing_activity":"rest","current_activity":{"kind":"rest","label":"休憩中","phase":"resting","revision":3}`, 1)
	body = strings.Replace(body,
		`"actor_id":"shiro","state":"waiting","activity_kind":"routine","routine_availability":"available","ongoing_activity":"sofa_chat"`,
		`"actor_id":"shiro","state":"running","activity_kind":"routine","routine_availability":"available","ongoing_activity":"sleep_window","current_activity":{"kind":"sleep","label":"就寝予定","phase":"sleep_window","revision":4}`, 1)
	projected, err := projectLivingHeartbeat([]byte(body))
	if err != nil {
		t.Fatalf("CORE canonical running Rest/Sleep contract rejected: %v", err)
	}
	actors := make(map[string]livingHeartbeatAgent, len(projected.Agents))
	for _, actor := range projected.Agents {
		actors[actor.ActorID] = actor
	}
	for actorID, want := range map[string]struct{ kind, ongoing string }{
		"mio":   {kind: "rest", ongoing: "rest"},
		"shiro": {kind: "sleep", ongoing: "sleep_window"},
	} {
		actor := actors[actorID]
		var current livingCurrentActivity
		if err := json.Unmarshal(actor.CurrentActivityRaw, &current); err != nil || current.Kind != want.kind || actor.OngoingActivity == nil || *actor.OngoingActivity != want.ongoing {
			t.Errorf("%s current=%+v ongoing=%v err=%v; want kind=%s ongoing=%s", actorID, current, actor.OngoingActivity, err, want.kind, want.ongoing)
		}
	}

	for name, invalid := range map[string]string{
		"rest annotation with sleep descriptor": strings.Replace(body, `"kind":"rest","label":"休憩中","phase":"resting","revision":3`, `"kind":"sleep","label":"就寝予定","phase":"sleep_window","revision":3`, 1),
		"sleep annotation with rest descriptor": strings.Replace(body, `"kind":"sleep","label":"就寝予定","phase":"sleep_window","revision":4`, `"kind":"rest","label":"休憩中","phase":"resting","revision":4`, 1),
	} {
		if _, err := projectLivingHeartbeat([]byte(invalid)); err == nil {
			t.Errorf("mismatched %s was accepted", name)
		}
	}
}

func TestLivingHeartbeatProjectionPreservesOnlyCanonicalCurrentActivity(t *testing.T) {
	body := []byte(`{"observed_at":"2026-11-21T00:00:00Z","agents":[{"actor_id":"mio","state":"running","current_activity":{"kind":"hobby","label":"ファッション中","phase":"active","revision":7,"task_id":"must-not-pass"}},{"actor_id":"shiro","state":"waiting"},{"actor_id":"kuro","state":"waiting"},{"actor_id":"midori","state":"waiting"},{"actor_id":"aka","state":"waiting"},{"actor_id":"ao","state":"waiting"},{"actor_id":"kin","state":"waiting"},{"actor_id":"gin","state":"waiting"}]}`)
	if safe, err := projectLivingHeartbeat(body); err != nil || len(safe.Agents) != 8 || safe.Agents[0].CurrentActivityRaw != nil {
		t.Fatal("private descriptor must be discarded locally")
	}
	body = []byte(strings.Replace(string(body), `,"task_id":"must-not-pass"`, "", 1))
	projected, err := projectLivingHeartbeat(body)
	if err != nil {
		t.Fatalf("curated current activity rejected: %v", err)
	}
	encoded, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"current_activity":{"kind":"hobby","label":"ファッション中","phase":"active","revision":7}`) || strings.Contains(string(encoded), "task_id") {
		t.Fatalf("canonical activity was not preserved as a safe object: %s", encoded)
	}
	for _, invalid := range []string{
		`{"kind":"private","label":"秘密の仕事","phase":"working","revision":7}`,
		`{"kind":"game","label":"secret game title","phase":"playing","revision":7}`,
		`{"kind":"sleep","label":"就寝中","phase":"sleep_window","revision":7}`,
		`{"kind":"chat","label":"ミオと会話中","phase":"talking","revision":7}`,
		`{"kind":"hobby","label":"読書中","phase":"assigned","revision":7}`,
		`{"kind":"work","label":"作業中","phase":"working","revision":0}`,
	} {
		bad := strings.Replace(string(body), `"kind":"hobby","label":"ファッション中","phase":"active","revision":7`, strings.Trim(invalid, "{}"), 1)
		if safe, err := projectLivingHeartbeat([]byte(bad)); err != nil || len(safe.Agents) != 8 || safe.Agents[0].CurrentActivityRaw != nil {
			t.Errorf("invalid current activity was not isolated: %s", invalid)
		}
	}
}

func TestLivingCurrentActivityAcceptsCanonicalGamePreparationPhase(t *testing.T) {
	for _, label := range []string{
		"NetHackを準備中",
		"Territory Commanderを準備中",
		"Survival Gardenを準備中",
		"ヘルツォーク・ツヴァイを準備中",
		"ゲームを準備中",
	} {
		if !validLivingCurrentActivity(livingCurrentActivity{Kind: "game", Label: label, Phase: "preparing", Revision: 1}, "mio") {
			t.Errorf("CORE GAME preparation descriptor rejected: %q", label)
		}
	}
	for _, activity := range []livingCurrentActivity{
		{Kind: "game", Label: "NetHackを準備中", Phase: "playing", Revision: 1},
		{Kind: "game", Label: "NetHackをプレイ中", Phase: "preparing", Revision: 1},
		{Kind: "game", Label: "未登録ゲームを準備中", Phase: "preparing", Revision: 1},
	} {
		if validLivingCurrentActivity(activity, "mio") {
			t.Errorf("noncanonical GAME phase/label combination accepted: %+v", activity)
		}
	}
}

func TestLivingHeartbeatProjectionAcceptsCanonicalTaskWorkWithoutPrivateContent(t *testing.T) {
	var body struct {
		ObservedAt string           `json:"observed_at"`
		Agents     []map[string]any `json:"agents"`
	}
	if err := json.Unmarshal(livingHeartbeatSeatedRestFixture(), &body); err != nil {
		t.Fatal(err)
	}
	body.Agents[0] = map[string]any{
		"actor_id": "mio", "state": "running", "activity_kind": "task",
		"title": "private-title-marker", "task_id": "private-task-marker", "prompt": "private-prompt-marker",
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	projected, err := projectLivingHeartbeat(encoded)
	if err != nil {
		t.Fatalf("canonical task work rejected: %v", err)
	}
	mio := projected.Agents[0]
	if mio.ActorID != "mio" || mio.State != "running" || mio.ActivityKind == nil || *mio.ActivityKind != "task" || mio.Title != nil {
		t.Fatalf("task work projection = %#v", mio)
	}
	public, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"private-title-marker", "private-task-marker", "private-prompt-marker"} {
		if strings.Contains(string(public), marker) {
			t.Errorf("private content was relayed: %s", marker)
		}
	}
}

func TestLivingCurrentActivityAcceptsOnlyApprovedRoutineJobLabels(t *testing.T) {
	for _, label := range []string{"活動中", "ComfyUI保守", "ログ整理", "歌詞収集", "FxEmbedの取得確認"} {
		if !validLivingCurrentActivity(livingCurrentActivity{Kind: "routine", Label: label, Phase: "active", Revision: 1}, "mio") {
			t.Errorf("approved CORE routine activity label rejected: %q", label)
		}
	}
	for _, activity := range []livingCurrentActivity{
		{Kind: "routine", Label: "private-job-title", Phase: "active", Revision: 1},
		{Kind: "routine", Label: "ComfyUI保守", Phase: "working", Revision: 1},
		{Kind: "work", Label: "ComfyUI保守", Phase: "active", Revision: 1},
	} {
		if validLivingCurrentActivity(activity, "mio") {
			t.Errorf("unapproved routine activity descriptor accepted: %+v", activity)
		}
	}
}

func TestLivingHeartbeatProjectionPreservesApprovedRoutineJobLabelsWithoutPrivateContent(t *testing.T) {
	for _, label := range []string{"活動中", "ComfyUI保守", "ログ整理", "歌詞収集", "FxEmbedの取得確認"} {
		t.Run(label, func(t *testing.T) {
			var body struct {
				ObservedAt string           `json:"observed_at"`
				Agents     []map[string]any `json:"agents"`
			}
			if err := json.Unmarshal(livingHeartbeatSeatedRestFixture(), &body); err != nil {
				t.Fatal(err)
			}
			body.Agents[0] = map[string]any{
				"actor_id": "mio", "state": "running", "activity_kind": "routine",
				"current_activity": map[string]any{"kind": "routine", "label": label, "phase": "active", "revision": 7},
				"title":            "private-title-marker", "task_id": "private-task-marker", "prompt": "private-prompt-marker",
			}
			encodedBody, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			projected, err := projectLivingHeartbeat(encodedBody)
			if err != nil {
				t.Fatalf("approved routine activity rejected: %v", err)
			}
			if projected.Agents[0].CurrentActivityRaw == nil {
				t.Fatalf("approved routine activity was omitted: %q", label)
			}
			public, err := json.Marshal(projected)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(public), `"kind":"routine","label":"`+label+`","phase":"active","revision":7`) {
				t.Errorf("approved routine activity was not preserved: %s", public)
			}
			for _, marker := range []string{"private-title-marker", "private-task-marker", "private-prompt-marker"} {
				if strings.Contains(string(public), marker) {
					t.Errorf("private content was relayed: %s", marker)
				}
			}
		})
	}
}

func TestLivingHeartbeatProjectionRejectsSeatedRestActivitiesForNonRoutineWork(t *testing.T) {
	for _, activity := range []string{"sofa_reading", "sofa_chat", "dining_tea", "dining_tea_chat"} {
		for _, kind := range []string{"board", "private", "game", "foreground", "task"} {
			t.Run(activity+"/"+kind, func(t *testing.T) {
				body := strings.Replace(
					string(livingHeartbeatSeatedRestFixture()),
					`"state":"waiting","routine_availability":"available","ongoing_activity":"sofa_reading"`,
					fmt.Sprintf(`"state":"running","activity_kind":%q,"routine_availability":"available","ongoing_activity":%q`, kind, activity),
					1,
				)
				if _, err := projectLivingHeartbeat([]byte(body)); err == nil {
					t.Fatalf("%s was accepted alongside %s work", activity, kind)
				}
			})
		}
	}
}

func TestLivingHeartbeatRelayProjectsSeatedRestActivitiesAndRejectsUnknown(t *testing.T) {
	var calls atomic.Int32
	var body atomic.Value
	body.Store(livingHeartbeatSeatedRestFixture())
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/viewer/living/heartbeat" || r.URL.RawQuery != "" {
			t.Errorf("CORE request = %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		if r.Header.Get("X-RenCrow-Client") != "RenCrow_PORTAL" || r.Header.Get(interactionProfileHeader) != "portal-living" {
			t.Errorf("CORE profile headers = %#v", r.Header)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body.Load().([]byte))
	}))
	defer core.Close()
	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeTailscaleServe
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/living/heartbeat", nil)
		req.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	good := request()
	if good.Code != http.StatusOK {
		t.Fatalf("heartbeat status=%d body=%s, want 200 with seated-rest activities", good.Code, good.Body.String())
	}
	var projected livingHeartbeatResponse
	if err := json.Unmarshal(good.Body.Bytes(), &projected); err != nil {
		t.Fatalf("heartbeat response is not JSON: %v", err)
	}
	if len(projected.Agents) != 8 || projected.Agents[0].OngoingActivity == nil || *projected.Agents[0].OngoingActivity != "sofa_reading" {
		t.Fatalf("seated-rest activity was not relayed: %#v", projected)
	}
	if string(projected.Agents[4].GameID) != `"nethack"` || projected.Agents[5].Title == nil || *projected.Agents[5].Title != "Private slot" {
		t.Fatalf("game/private actor projection changed: %#v %#v", projected.Agents[4], projected.Agents[5])
	}

	body.Store([]byte(strings.Replace(string(livingHeartbeatSeatedRestFixture()), `"dining_tea_chat"`, `"unknown_rest"`, 1)))
	bad := request()
	if bad.Code != http.StatusServiceUnavailable || !strings.Contains(bad.Body.String(), "living heartbeat unavailable") {
		t.Fatalf("unknown activity status=%d body=%s, want generic 503", bad.Code, bad.Body.String())
	}
	if strings.Contains(bad.Body.String(), "unknown_rest") || calls.Load() != 2 {
		t.Fatalf("unknown activity escaped projection or CORE call count changed: calls=%d body=%s", calls.Load(), bad.Body.String())
	}
}

func TestLivingHeartbeatGameIDMustBeAStringAndIsProjected(t *testing.T) {
	base := `{"observed_at":"2026-11-14T01:02:03Z","agents":[{"actor_id":"mio","state":"running","activity_kind":"game","game_id":%s},{"actor_id":"shiro","state":"waiting"},{"actor_id":"kuro","state":"waiting"},{"actor_id":"midori","state":"waiting"},{"actor_id":"aka","state":"waiting"},{"actor_id":"ao","state":"waiting"},{"actor_id":"kin","state":"waiting"},{"actor_id":"gin","state":"waiting"}]}`
	for _, gameID := range []string{"nethack", "territory_commander", "survival_garden", "herzog_zwei"} {
		projected, err := projectLivingHeartbeat([]byte(fmt.Sprintf(base, fmt.Sprintf("%q", gameID))))
		if err != nil {
			t.Fatalf("valid game_id %q rejected: %v", gameID, err)
		}
		if got := string(projected.Agents[0].GameID); got != fmt.Sprintf("%q", gameID) {
			t.Errorf("projected game_id = %s, want %q", got, gameID)
		}
	}
	unknown, err := projectLivingHeartbeat([]byte(fmt.Sprintf(base, `"other-game"`)))
	if err != nil {
		t.Fatalf("unknown string game_id rejected: %v", err)
	}
	if len(unknown.Agents[0].GameID) != 0 {
		t.Fatalf("unknown game_id should project only the game category, got %s", unknown.Agents[0].GameID)
	}
	for _, invalid := range []string{`null`, `1`, `true`, `{}`, `[]`} {
		t.Run(invalid, func(t *testing.T) {
			if _, err := projectLivingHeartbeat([]byte(fmt.Sprintf(base, invalid))); err == nil {
				t.Fatalf("game_id %s was accepted", invalid)
			}
		})
	}
}

func TestLivingHeartbeatProjectionRequiresEightUniqueRegisteredActors(t *testing.T) {
	for _, body := range []string{
		`{"observed_at":"2026-11-14T00:00:00Z","agents":[{"actor_id":"mio","state":"waiting"}]}`,
		`{"observed_at":"2026-11-14T00:00:00Z","agents":[{"actor_id":"mio","state":"waiting"},{"actor_id":"mio","state":"waiting"},{"actor_id":"mio","state":"waiting"},{"actor_id":"mio","state":"waiting"},{"actor_id":"mio","state":"waiting"},{"actor_id":"mio","state":"waiting"},{"actor_id":"mio","state":"waiting"},{"actor_id":"mio","state":"waiting"}]}`,
	} {
		if _, err := projectLivingHeartbeat([]byte(body)); err == nil {
			t.Errorf("projectLivingHeartbeat accepted invalid actor set: %s", body)
		}
	}
}

func TestLivingHeartbeatProjectionRejectsInvalidWaitingActivity(t *testing.T) {
	base := `{"observed_at":"2026-11-14T00:00:00Z","agents":[{"actor_id":"mio","state":"waiting"},{"actor_id":"shiro","state":"waiting"},{"actor_id":"kuro","state":"waiting"},{"actor_id":"midori","state":"waiting"},{"actor_id":"aka","state":"waiting"},{"actor_id":"ao","state":"waiting"},{"actor_id":"kin","state":"waiting"},{"actor_id":"gin","state":"waiting"}]}`
	for _, body := range []string{
		strings.Replace(base, `"state":"waiting"}`, `"state":"running","routine_availability":"available"}`, 1),
		strings.Replace(base, `"state":"waiting"}`, `"state":"waiting","routine_availability":"maybe"}`, 1),
		strings.Replace(base, `"state":"waiting"}`, `"state":"waiting","ongoing_activity":"rest"}`, 1),
		strings.Replace(base, `"state":"waiting"}`, `"state":"waiting","routine_availability":"disabled","ongoing_activity":"rest"}`, 1),
		strings.Replace(base, `"state":"waiting"}`, `"state":"running","activity_kind":"board","routine_availability":"available","ongoing_activity":"moving_home"}`, 1),
		strings.Replace(base, `"state":"waiting"}`, `"state":"running","activity_kind":"routine","routine_availability":"available","ongoing_activity":"rest"}`, 1),
	} {
		if _, err := projectLivingHeartbeat([]byte(body)); err == nil {
			t.Errorf("projectLivingHeartbeat accepted invalid waiting activity: %s", body)
		}
	}
}

func TestLivingHeartbeatRelayBoundsCOREResponseAndRejectsRedirect(t *testing.T) {
	for _, test := range []struct {
		name    string
		handler http.HandlerFunc
	}{
		{
			name: "oversized",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"observed_at":"`+strings.Repeat("x", livingHeartbeatBodyLimit)+`"}`)
			},
		},
		{
			name: "redirect",
			handler: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "http://example.invalid/viewer/living/heartbeat", http.StatusFound)
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			core := httptest.NewServer(test.handler)
			defer core.Close()
			cfg := DefaultConfig()
			cfg.CoreURL = core.URL
			handler, err := NewHandler(cfg)
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/living/heartbeat", nil))
			if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("status=%d content-type=%q body=%s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "example.invalid") || strings.Contains(rec.Body.String(), "xxxxx") {
				t.Fatalf("upstream response escaped: %s", rec.Body.String())
			}
		})
	}
}

func TestWorldPOCRoutesKeepPortalAuthentication(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got := r.Header.Get(authenticatedActorHeader); got == "" {
			t.Error("authenticated World PoC request must forward PORTAL actor")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeTailscaleServe
	cfg.EnableWorldPOC = true
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{"/world-poc", "/world-poc.js", "/world-poc.css", "/api/world-poc/viewer/world/snapshot"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauthenticated %s status = %d, want 401", target, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("unauthenticated World PoC request reached CORE: calls=%d", calls.Load())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/world-poc/viewer/world/snapshot", nil)
	req.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("authenticated snapshot status=%d calls=%d", rec.Code, calls.Load())
	}
}

func TestWorldPOCServesStandalonePageAndAssets(t *testing.T) {
	cfg := DefaultConfig()
	cfg.EnableWorldPOC = true
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	page := httptest.NewRecorder()
	handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/world-poc", nil))
	if page.Code != http.StatusOK {
		t.Fatalf("page status = %d", page.Code)
	}
	for _, marker := range []string{"LCP", "Workplace", "未測量", "unverified", "/world-poc.js", "/world-poc.css", "/assets/other_presence.js"} {
		if !strings.Contains(page.Body.String(), marker) {
			t.Errorf("World PoC page missing %q", marker)
		}
	}
	for _, forbidden := range []string{"portal.js", "IdleChat", "Task"} {
		if strings.Contains(page.Body.String(), forbidden) {
			t.Errorf("World PoC page must not load or trigger %q", forbidden)
		}
	}
	for _, target := range []string{"/world-poc.js", "/world-poc.css"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d", target, rec.Code)
		}
	}
	for _, target := range []string{"/assets/world-poc.html", "/assets/world-poc.js", "/assets/world-poc.css"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("PoC asset alias %s status = %d, want 404", target, rec.Code)
		}
	}
}

func TestPortalOtherPresenceProxyIsScopedAndUsesTrustedProfile(t *testing.T) {
	var calls atomic.Int32
	var gotPath, gotProfile, gotClient string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotPath = r.URL.Path
		gotProfile = r.Header.Get(interactionProfileHeader)
		gotClient = r.Header.Get("X-RenCrow-Client")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/other/viewer/surface-presence", strings.NewReader(`{"protocol_version":2,"viewer_client_id":"other-tab","action":"register"}`))
	req.Header.Set("Origin", "http://portal.example")
	req.Header.Set("X-RenCrow-Client", "RenCrow_CMD")
	req.Header.Set(interactionProfileHeader, "cmd-control")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("presence status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotPath != "/viewer/surface-presence" || gotClient != "RenCrow_PORTAL" || gotProfile != "portal-other" {
		t.Fatalf("CORE proxy path=%q client=%q profile=%q", gotPath, gotClient, gotProfile)
	}

	blocked := []struct {
		method string
		path   string
		origin string
		want   int
	}{
		{method: http.MethodGet, path: "/api/other/viewer/surface-presence", want: http.StatusMethodNotAllowed},
		{method: http.MethodPost, path: "/api/other/viewer/idlechat/status", want: http.StatusNotFound},
		{method: http.MethodPost, path: "/api/other/viewer/surface-presence/extra", want: http.StatusNotFound},
		{method: http.MethodPost, path: "/api/other/viewer/surface-presence?unused=1", origin: "http://portal.example", want: http.StatusBadRequest},
		{method: http.MethodPost, path: "/api/other/viewer/surface-presence", origin: "http://attacker.example", want: http.StatusForbidden},
	}
	for _, test := range blocked {
		req := httptest.NewRequest(test.method, "http://portal.example"+test.path, strings.NewReader(`{}`))
		if test.origin != "" {
			req.Header.Set("Origin", test.origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != test.want {
			t.Errorf("%s %s status=%d want %d body=%s", test.method, test.path, rec.Code, test.want, rec.Body.String())
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("CORE calls=%d want 1", calls.Load())
	}
}

func TestOtherPresenceWebLifecycle(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("node is required in CI to test other presence lifecycle: %v", err)
		}
		t.Skipf("node not found; skipping other presence lifecycle tests: %v", err)
	}
	script, err := filepath.Abs(filepath.Join("webtest", "other_presence_lifecycle.test.js"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, script)
	cmd.Dir = filepath.Dir(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node other_presence_lifecycle.test.js failed: %v\n%s", err, out)
	}
}

func TestWorldPOCStoreStateMachine(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("node is required in CI to test the World PoC store: %v", err)
		}
		t.Skipf("node not found; skipping World PoC store test: %v", err)
	}
	script, err := filepath.Abs(filepath.Join("webtest", "world-poc.test.js"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, script)
	cmd.Dir = filepath.Dir(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node world-poc.test.js failed: %v\n%s", err, out)
	}
}

func TestPortalIdleChatProxyUsesDedicatedInteractionProfile(t *testing.T) {
	var gotProfile string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotProfile = r.Header.Get("X-RenCrow-Interaction-Profile")
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/idlechat/viewer/idlechat/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if gotProfile != "portal-idlechat" {
		t.Fatalf("X-RenCrow-Interaction-Profile = %q, want portal-idlechat", gotProfile)
	}
}

func TestPortalSurfacePresenceUsesModeProfile(t *testing.T) {
	var gotProfile, gotPath string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotProfile = r.Header.Get("X-RenCrow-Interaction-Profile")
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		mode    string
		profile string
	}{
		{mode: "chat", profile: "portal-chat"},
		{mode: "idlechat", profile: "portal-idlechat"},
		{mode: "games", profile: "portal-games"},
	} {
		req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/"+test.mode+"/viewer/surface-presence", strings.NewReader(`{"protocol_version":2,"viewer_client_id":"tab-1","action":"register"}`))
		req.Header.Set("Origin", "http://portal.example")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", test.mode, rec.Code, rec.Body.String())
		}
		if gotProfile != test.profile || gotPath != "/viewer/surface-presence" {
			t.Fatalf("%s profile=%q path=%q", test.mode, gotProfile, gotPath)
		}
	}
}

func TestPortalGamesUsesDedicatedProfileAndAllowlist(t *testing.T) {
	var gotProfile, gotPath string
	var gotBody []byte
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotProfile = r.Header.Get("X-RenCrow-Interaction-Profile")
		gotPath = r.URL.Path
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, gameID := range []string{"nethack", "survival_garden", "territory_commander", "herzog_zwei"} {
		body := `{"game_id":"` + gameID + `","personas":["mio"],"turns":8,"mode":"auto","reason":"Agent Play test"}`
		req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/games/viewer/games/launch", strings.NewReader(body))
		req.Header.Set("Origin", "http://portal.example")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("%s launch status = %d, want 202 body=%s", gameID, rec.Code, rec.Body.String())
		}
		if gotProfile != "portal-games" || gotPath != "/viewer/games/launch" {
			t.Fatalf("%s profile=%q path=%q", gameID, gotProfile, gotPath)
		}
		if string(gotBody) != body {
			t.Errorf("%s launch body = %s, want unchanged body %s", gameID, gotBody, body)
		}
	}

	for _, blocked := range []string{
		"/api/games/viewer/games/decision",
		"/api/games/viewer/games/result",
		"/api/games/viewer/debug/system",
		"/api/games/viewer/games/observer-api/games/sessions/nh-1/summary",
	} {
		blockedRec := httptest.NewRecorder()
		blockedReq := httptest.NewRequest(http.MethodPost, blocked, strings.NewReader(`{}`))
		handler.ServeHTTP(blockedRec, blockedReq)
		if blockedRec.Code != http.StatusForbidden {
			t.Errorf("%s status = %d, want 403", blocked, blockedRec.Code)
		}
	}
}

func TestPortalGamesObserverProxyIsSameOriginFrameable(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/viewer/games/observer" {
			t.Fatalf("core path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = io.WriteString(w, "<!doctype html><title>Observer</title>")
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/viewer/games/observer?session=nh-1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options = %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'self'") {
		t.Fatalf("observer CSP = %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "style-src 'self' 'unsafe-inline'") {
		t.Fatalf("observer CSP must allow title-owned dynamic styles: %q", got)
	}
	if got := rec.Header().Get("Content-Security-Policy"); strings.Contains(got, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("observer CSP must not allow inline scripts: %q", got)
	}
}

func TestPortalGamesEndpointAllowlist(t *testing.T) {
	allowed := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/health"},
		{http.MethodPost, "/viewer/surface-presence"},
		{http.MethodGet, "/viewer/games/status"},
		{http.MethodGet, "/viewer/games/sessions"},
		{http.MethodGet, "/viewer/games/events"},
		{http.MethodGet, "/viewer/games/observer"},
		{http.MethodGet, "/viewer/games/observer-api/games/sessions/nh-1/frames"},
		{http.MethodPost, "/viewer/games/launch"},
		{http.MethodPost, "/viewer/games/observer-api/games/sessions/nh-1/retry"},
		{http.MethodPost, "/viewer/games/observer-api/games/sessions/nh-1/start_over"},
	}
	for _, test := range allowed {
		if !portalEndpointAllowed(ModeGames, test.method, test.path) {
			t.Errorf("Games should allow %s %s", test.method, test.path)
		}
	}
	blocked := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/viewer/games/decision"},
		{http.MethodPost, "/viewer/games/result"},
		{http.MethodPost, "/viewer/games/observer-api/games/sessions/nh-1/summary"},
		{http.MethodPost, "/stt/chat-input"},
		{http.MethodPost, "/viewer/games/observer-api/games/launch"},
		{http.MethodGet, "/viewer/debug/system"},
	}
	for _, test := range blocked {
		if portalEndpointAllowed(ModeGames, test.method, test.path) {
			t.Errorf("Games must reject %s %s", test.method, test.path)
		}
	}
}

func TestPortalChatAllowsOnlyPublicRecipientAndAudioControlContracts(t *testing.T) {
	tests := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/viewer/conversation/events"},
		{http.MethodPost, "/viewer/recipient-selection"},
		{http.MethodPost, "/viewer/active-control"},
		{http.MethodGet, "/viewer/tts/audio"},
		{http.MethodPost, "/viewer/tts/playback-ack"},
		{http.MethodGet, "/stt"},
		{http.MethodPost, "/stt/chat-input"},
	}
	for _, mode := range []Mode{ModeChat, ModeIdleChat} {
		if !portalEndpointAllowed(mode, http.MethodPost, "/viewer/surface-presence") {
			t.Errorf("%s must allow surface presence", mode)
		}
		for _, path := range []string{"/viewer/idlechat/start", "/viewer/idlechat/stop"} {
			if portalEndpointAllowed(mode, http.MethodPost, path) {
				t.Errorf("%s must reject manual IdleChat control %s", mode, path)
			}
		}
	}
	if !portalEndpointAllowed(ModeIdleChat, http.MethodPost, "/viewer/idlechat/playback") {
		t.Fatal("IdleChat must allow the explicit Topic Stock playback contract")
	}
	if portalEndpointAllowed(ModeChat, http.MethodPost, "/viewer/idlechat/playback") {
		t.Fatal("Chat must not control IdleChat Topic Stock playback")
	}
	for _, test := range tests {
		if !portalEndpointAllowed(Mode("chat"), test.method, test.path) {
			t.Errorf("Chat should allow %s %s", test.method, test.path)
		}
		if portalEndpointAllowed(ModeIdleChat, test.method, test.path) {
			t.Errorf("IdleChat must reject %s %s", test.method, test.path)
		}
	}
	if portalEndpointAllowed(ModeIdleChat, http.MethodGet, "/viewer/conversation/events") {
		t.Fatal("IdleChat must not access the response-first Chat conversation stream")
	}
	for _, path := range []string{"/viewer/stt/admin/restart", "/viewer/debug/system", "/viewer/llm-ops/restart"} {
		if portalEndpointAllowed(Mode("chat"), http.MethodPost, path) || portalEndpointAllowed(Mode("chat"), http.MethodGet, path) {
			t.Errorf("Chat must reject administrative endpoint %s", path)
		}
	}
}

func TestPortalIdleChatRendersExactlyThreeBottomPlaybackControls(t *testing.T) {
	page, err := webFiles.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	body := string(page)
	start := strings.Index(body, `class="room-idlechat-playback-footer"`)
	if start < 0 {
		t.Fatal("IdleChat playback footer is missing")
	}
	end := strings.Index(body[start:], `</footer>`)
	if end < 0 {
		t.Fatal("IdleChat playback footer is incomplete")
	}
	footer := body[start : start+end]
	if count := strings.Count(footer, "<button"); count != 3 {
		t.Fatalf("playback button count=%d want=3", count)
	}
	for _, label := range []string{"再生", "スキップ（次の話題）", "前の話題"} {
		if !strings.Contains(footer, label) {
			t.Fatalf("playback label %q is missing", label)
		}
	}
}

func TestPortalChatScriptUsesCoreRecipientTTSAndSTTContracts(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`post('/viewer/recipient-selection'`,
		`post('/viewer/active-control'`,
		`api('/viewer/tts/audio')`,
		`post('/viewer/tts/playback-ack'`,
		`api('/stt')`,
		`navigator.mediaDevices.getUserMedia`,
		`navigator.mediaDevices.getDisplayMedia`,
		`form.append('attachments', file, file.name)`,
		`Number(accepted.attachment_count || 0) !== attachments.length`,
		`payload.character_id || payload.characterId || payload.actor || payload.speaker || payload.from || event.from`,
		`const ttsPreferenceStorageKey = 'rencrow.portal.ttsPreference';`,
		`localStorage.getItem(ttsPreferenceStorageKey) === 'off'`,
		`await unlockTTSPlayback();`,
		`await setActiveControl('audio', 'claim', 'portal_tts_on');`,
		"if (!await enableTTS()) {\n        finishTurnRequest(request, 'failed');\n        return;",
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("PORTAL control contract marker %q is missing", marker)
		}
	}
}

func TestPortalIdleChatStatusIgnoresOutOfOrderRefreshResults(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`let statusRefreshGeneration = 0;`,
		`const refreshGeneration = ++statusRefreshGeneration;`,
		`if (refreshGeneration !== statusRefreshGeneration) return false;`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("IdleChat status ordering marker %q is missing", marker)
		}
	}
}

func TestPuruPuruHostPreservesUpstreamMotionInputs(t *testing.T) {
	host, err := webFiles.ReadFile("web/purupuru/runtime-host.js")
	if err != nil {
		t.Fatal(err)
	}
	hostScript := string(host)
	for _, marker := range []string{
		`window.addEventListener('pointermove'`,
		`index.html?mode=portal&transparent=1`,
		`mouseFollowEnabled: false`,
		`controlPanelLeft: VIRTUAL_STAGE.width - 20 - Math.min(448, VIRTUAL_STAGE.width - 40)`,
		`runtime.setPointer(latestPointer.x, latestPointer.y)`,
		`runtime.setVoiceLevel(0)`,
	} {
		if !strings.Contains(hostScript, marker) {
			t.Errorf("PuruPuru host motion marker %q is missing", marker)
		}
	}
	if strings.Contains(hostScript, `runtime.setInput({voiceRaw: 0, angleX: 0, angleY: 0})`) {
		t.Error("PuruPuru host must not reset pose from a voice initialization")
	}
	if strings.Contains(hostScript, `index.html?mode=obs`) {
		t.Error("PuruPuru host must not reuse standalone OBS behavior as PORTAL behavior")
	}

	portalScript, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(portalScript), `setAvatarInput(actor, {voiceRaw: 0});`) {
		t.Error("PORTAL ready handler must initialize voice without resetting pose")
	}
}

func TestPortalChatGuardsRecipientUntilMatchingResponse(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`const requestStates = new Map();`,
		`const requestsBySubmissionID = new Map();`,
		`viewer_client_id: viewerClientID`,
		`input_source: inputSource`,
		`user_id: viewerUserID`,
		`device_name: viewerDeviceName`,
		`send('stt')`,
		`fields.protocol_version = 2;`,
		`fields.client_submission_id = clientSubmissionID;`,
		`request.traceID = boundedCorrelationID(accepted && accepted.trace_id);`,
		`requestsByTraceID.set(request.traceID, request);`,
		`type === 'agent.response' && String(event && event.to || '').toLowerCase() === 'user'`,
		`if (blockingRequest()) return;`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("PORTAL request guard marker %q is missing", marker)
		}
	}
}

func TestPortalPendingChatStatusUsesMatchingAgentStart(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	handler := sliceBetween(t, body, "events.onmessage = (message) => {", "events.onerror = () =>")
	if !strings.Contains(handler, `event.type === 'agent.start'`) {
		t.Fatal("pending chat status must use agent.start after public body deltas are removed")
	}
	if !strings.Contains(handler, `request === blockingRequest() && event.type === 'agent.start' && request.traceID === boundedCorrelationID(event.trace_id)`) {
		t.Fatal("pending chat status must require the same trace as the active request")
	}
	if strings.Contains(handler, `event.type === 'agent.thinking'`) {
		t.Fatal("pending chat status must not depend on public body delta events")
	}
}

func TestPortalChatRendersBoundedEventCorrelationMetadata(t *testing.T) {
	script, err := webFiles.ReadFile("web/portal.js")
	if err != nil {
		t.Fatal(err)
	}
	body := string(script)
	for _, marker := range []string{
		`function boundedEventAttribute`,
		`row.dataset.traceId = boundedEventAttribute(event.trace_id);`,
		`row.dataset.eventType = boundedEventAttribute(event.type);`,
		`row.dataset.actor = actor;`,
	} {
		if !strings.Contains(body, marker) {
			t.Errorf("PORTAL event correlation marker %q is missing", marker)
		}
	}
}

func TestPortalChatRejectsCrossOriginWrite(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/chat/viewer/send", strings.NewReader(`{"message":"hello"}`))
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if calls.Load() != 0 {
		t.Fatalf("cross-origin write reached CORE: calls=%d", calls.Load())
	}
}

func TestPortalChatRejectsCrossOriginSTTWebSocket(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusSwitchingProtocols)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://portal.example/api/chat/stt", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if calls.Load() != 0 {
		t.Fatalf("cross-origin STT reached CORE: calls=%d", calls.Load())
	}
}

func TestPortalReadinessReflectsCoreReady(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ready" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"status":"unavailable"`) ||
		!strings.Contains(rec.Body.String(), `"core_status":503`) ||
		!strings.Contains(rec.Body.String(), `"runtime":"go"`) {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestPortalAllowsCoreSizedMultipartViewerSend(t *testing.T) {
	var received int64
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/viewer/send" {
			http.NotFound(w, r)
			return
		}
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			t.Fatalf("read proxied multipart body: %v", err)
		}
		received = n
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	body := strings.NewReader(strings.Repeat("x", 3<<20))
	req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/chat/viewer/send", body)
	req.Header.Set("Origin", "http://portal.example")
	req.Header.Set("Content-Type", "multipart/form-data; boundary=portal-test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 body=%s", rec.Code, rec.Body.String())
	}
	if received != 3<<20 {
		t.Fatalf("CORE received %d bytes, want %d", received, 3<<20)
	}
}

func TestPortalTailscaleServeProtectsSurfacesButNotHealth(t *testing.T) {
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ready" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.AuthMode = AuthModeTailscaleServe
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{
		"/",
		"/assets/portal.js",
		"/api/chat/viewer/events",
		"/api/chat/viewer/conversation/events",
		"/viewer/games/observer",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s status = %d, want 401", target, rec.Code)
		}
	}

	for _, target := range []string{"/health/live", "/health/ready"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want public 200: %s", target, rec.Code, rec.Body.String())
		}
	}
}

func TestPortalTailscaleServeRequiresExactlyOneBoundedValidLogin(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AuthMode = AuthModeTailscaleServe
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		setup func(*http.Request)
	}{
		{name: "missing", setup: func(*http.Request) {}},
		{name: "duplicate", setup: func(r *http.Request) {
			r.Header.Add("Tailscale-User-Login", "ren@example.com")
			r.Header.Add("Tailscale-User-Login", "other@example.com")
		}},
		{name: "empty", setup: func(r *http.Request) {
			r.Header.Set("Tailscale-User-Login", " ")
		}},
		{name: "comma-delimited", setup: func(r *http.Request) {
			r.Header.Set("Tailscale-User-Login", "ren@example.com,other@example.com")
		}},
		{name: "control", setup: func(r *http.Request) {
			r.Header.Set("Tailscale-User-Login", "ren@example.com\x00")
		}},
		{name: "too-long", setup: func(r *http.Request) {
			r.Header.Set("Tailscale-User-Login", strings.Repeat("a", tailscaleUserLoginMaxBytes+1))
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/chat", nil)
			test.setup(req)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
		})
	}

	req := httptest.NewRequest(http.MethodGet, "/chat", nil)
	req.Header.Set("Tailscale-User-Login", "ren@example.com")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid login status = %d, want 200", rec.Code)
	}
}

func TestPortalTailscaleServeExposesBoundedActorAndSanitizesProxyHeaders(t *testing.T) {
	const login = "ren@example.com"
	digest := sha256.Sum256([]byte(login))
	wantActor := tailscaleActorPrefix + hex.EncodeToString(digest[:])
	var gotHeaders http.Header
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		w.Header().Set("Tailscale-User-Login", login)
		w.Header().Set("X-RenCrow-Authenticated-Actor", "core-spoof")
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.AuthMode = AuthModeTailscaleServe
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/chat/viewer/send", strings.NewReader(`{"message":"hello"}`))
	req.Header.Set("Origin", "http://portal.example")
	req.Header.Set("Tailscale-User-Login", login)
	req.Header.Set("Tailscale-User-Name", "Ren")
	req.Header.Set("Tailscale-User-Profile-Picture", "https://example.invalid/avatar")
	req.Header.Set("X-RenCrow-Authenticated-Actor", "client-spoof")
	req.Header.Set("X-RenCrow-Client", "client-spoof")
	req.Header.Set("X-RenCrow-Interaction-Profile", "client-spoof")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-RenCrow-Authenticated-Actor"); got != wantActor {
		t.Fatalf("response actor = %q, want %q", got, wantActor)
	}
	if got := rec.Header().Values("X-RenCrow-Authenticated-Actor"); len(got) != 1 {
		t.Fatalf("response actor header count = %d, want 1: %#v", len(got), got)
	}
	if strings.Contains(rec.Header().Get("X-RenCrow-Authenticated-Actor"), login) {
		t.Fatal("response actor must not contain the raw login")
	}
	if rec.Header().Get("Tailscale-User-Login") != "" {
		t.Fatal("response must not return the raw Tailscale login")
	}
	for name := range gotHeaders {
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "tailscale-user-") {
			t.Fatalf("CORE received stripped Tailscale header %q", name)
		}
	}
	if got := gotHeaders.Get("X-RenCrow-Authenticated-Actor"); got != wantActor {
		t.Fatalf("CORE actor = %q, want %q", got, wantActor)
	}
	if got := gotHeaders.Get("X-RenCrow-Client"); got != "RenCrow_PORTAL" {
		t.Fatalf("CORE client = %q, want RenCrow_PORTAL", got)
	}
	if got := gotHeaders.Get("X-RenCrow-Interaction-Profile"); got != "portal-chat" {
		t.Fatalf("CORE profile = %q, want portal-chat", got)
	}
}

func TestPortalTailscaleServeScopesV2ConversationEventsAndRequiresIdentity(t *testing.T) {
	const login = "ren@example.com"
	digest := sha256.Sum256([]byte(login))
	wantActor := tailscaleActorPrefix + hex.EncodeToString(digest[:])
	var coreCalls atomic.Int32
	var gotPath string
	var gotHeaders http.Header
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreCalls.Add(1)
		gotPath = r.URL.Path
		gotHeaders = r.Header.Clone()
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, ": connected\n\n")
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.AuthMode = AuthModeTailscaleServe
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	unauthenticated := httptest.NewRecorder()
	handler.ServeHTTP(unauthenticated, httptest.NewRequest(http.MethodGet, "/api/chat/viewer/conversation/events", nil))
	if unauthenticated.Code != http.StatusUnauthorized || coreCalls.Load() != 0 {
		t.Fatalf("missing identity status=%d CORE calls=%d, want 401 and no CORE request", unauthenticated.Code, coreCalls.Load())
	}

	req := httptest.NewRequest(http.MethodGet, "http://portal.example/api/chat/viewer/conversation/events", nil)
	req.Header.Set("Origin", "http://portal.example")
	req.Header.Set("Tailscale-User-Login", login)
	req.Header.Set("Tailscale-User-Name", "Ren")
	req.Header.Set("X-RenCrow-Authenticated-Actor", "client-spoof")
	req.Header.Set("X-RenCrow-Client", "client-spoof")
	req.Header.Set("X-RenCrow-Interaction-Profile", "client-spoof")
	got := httptest.NewRecorder()
	handler.ServeHTTP(got, req)
	if got.Code != http.StatusOK || coreCalls.Load() != 1 {
		t.Fatalf("authenticated status=%d CORE calls=%d body=%s", got.Code, coreCalls.Load(), got.Body.String())
	}
	if gotPath != "/viewer/conversation/events" {
		t.Fatalf("CORE path=%q, want scoped conversation SSE route", gotPath)
	}
	if got := gotHeaders.Get("X-RenCrow-Authenticated-Actor"); got != wantActor {
		t.Fatalf("CORE actor=%q, want derived actor %q", got, wantActor)
	}
	if got := gotHeaders.Get("X-RenCrow-Interaction-Profile"); got != "portal-chat" {
		t.Fatalf("CORE interaction profile=%q, want portal-chat", got)
	}
	if got := gotHeaders.Get("X-RenCrow-Client"); got != "RenCrow_PORTAL" {
		t.Fatalf("CORE client=%q, want RenCrow_PORTAL", got)
	}
	for name := range gotHeaders {
		if strings.HasPrefix(strings.ToLower(name), "tailscale-user-") {
			t.Fatalf("CORE received raw Tailscale identity header %q", name)
		}
	}
	if strings.Contains(gotHeaders.Get("X-RenCrow-Authenticated-Actor"), login) || strings.Contains(got.Body.String(), login) {
		t.Fatal("raw login escaped through the scoped event proxy")
	}
}

func TestPortalTailscaleServeSetsActorOnPageAndAssetResponses(t *testing.T) {
	const login = "ren@example.com"
	digest := sha256.Sum256([]byte(login))
	wantActor := tailscaleActorPrefix + hex.EncodeToString(digest[:])
	cfg := DefaultConfig()
	cfg.AuthMode = AuthModeTailscaleServe
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{"/chat", "/assets/portal.js"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Tailscale-User-Login", login)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d", target, rec.Code)
		}
		if got := rec.Header().Get("X-RenCrow-Authenticated-Actor"); got != wantActor {
			t.Fatalf("%s actor = %q, want %q", target, got, wantActor)
		}
		if strings.Contains(rec.Header().Get("X-RenCrow-Authenticated-Actor"), login) {
			t.Fatalf("%s actor must not contain raw login", target)
		}
	}
}

func TestPortalDisabledAuthStripsUntrustedIdentityHeadersBeforeCore(t *testing.T) {
	var gotHeaders http.Header
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeaders = r.Header.Clone()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://portal.example/api/chat/viewer/send", strings.NewReader(`{"message":"hello"}`))
	req.Header.Set("Origin", "http://portal.example")
	req.Header.Set("Tailscale-User-Login", "ren@example.com")
	req.Header.Set("Tailscale-User-Name", "Ren")
	req.Header.Set("X-RenCrow-Authenticated-Actor", "client-spoof")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}
	for name := range gotHeaders {
		if strings.HasPrefix(strings.ToLower(name), "tailscale-user-") {
			t.Fatalf("CORE received stripped identity header %q", name)
		}
	}
	if got := gotHeaders.Get("X-RenCrow-Authenticated-Actor"); got != "" {
		t.Fatalf("disabled auth must not forward spoofed actor, got %q", got)
	}
}

func TestWorldHomeHouseAssetMatchesPinnedDigest(t *testing.T) {
	verified, err := worldHomeHouseAssetMatches()
	if err != nil {
		t.Fatal(err)
	}
	if !verified {
		t.Fatal("embedded HOUSE asset does not match the pinned WORLD scene digest")
	}
}

func TestWorldHomeRouteRejectsUnverifiedHouseAsset(t *testing.T) {
	h := &handler{cfg: Config{EnableWorldHome: true}, worldHomeHouseVerified: false}
	rec := httptest.NewRecorder()
	h.serveLivingWorldAPI(rec, httptest.NewRequest(http.MethodGet, "/api/living/world", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("unverified HOUSE digest status=%d, want 503", rec.Code)
	}
}

func TestWorldHomeRouteIsOptInAndUsesOnlyFixedReadPath(t *testing.T) {
	var calls atomic.Int32
	var gotPath, gotQuery, gotProfile, gotClient, gotHost string
	var gotAuthorization, gotCookie, gotWorldToken, gotForwarded, gotVia, gotRealIP string
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotProfile = r.Header.Get(interactionProfileHeader)
		gotClient = r.Header.Get("X-RenCrow-Client")
		gotHost = r.Host
		gotAuthorization = r.Header.Get("Authorization")
		gotCookie = r.Header.Get("Cookie")
		gotWorldToken = r.Header.Get("X-World-Token")
		gotForwarded = r.Header.Get("Forwarded") + r.Header.Get("X-Forwarded-For") + r.Header.Get("X-Forwarded-Host")
		gotVia = r.Header.Get("Via")
		gotRealIP = r.Header.Get("X-Real-IP")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"scene_sha256":"602a80fee5ce300ecfd3bee8cb4b316f4b3c95a6fda207a14cc95e06aaac840e","state_seq":1,"observed_at":"2026-11-14T00:00:00Z","actors":[{"id":"mio","target_slot_id":"meeting-mio"}]}`)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.EnableWorldHome {
		t.Fatal("WORLD HOUSE view unexpectedly enabled by default")
	}
	for _, target := range []string{"/api/living/world", "/api/living/world?unused=1"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("disabled %s status = %d, want 404", target, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("disabled WORLD view reached CORE: calls=%d", calls.Load())
	}

	cfg.EnableWorldHome = true
	handler, err = NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/living/world", nil)
	req.Header.Set(interactionProfileHeader, "spoofed-profile")
	req.Header.Set("X-RenCrow-Client", "spoofed-client")
	req.Header.Set("Authorization", "Bearer world-token-must-not-forward")
	req.Header.Set("Cookie", "world_token=must-not-forward")
	req.Header.Set("X-World-Token", "must-not-forward")
	req.Header.Set("Forwarded", "for=198.51.100.4")
	req.Header.Set("X-Forwarded-For", "198.51.100.4")
	req.Header.Set("X-Forwarded-Host", "spoofed.example")
	req.Header.Set("X-Real-IP", "198.51.100.4")
	req.Header.Set("Via", "1.1 browser")
	req.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"state_seq":1`) || !strings.Contains(rec.Body.String(), `"target_slot_id":"meeting-mio"`) {
		t.Fatalf("WORLD response status=%d body=%s", rec.Code, rec.Body.String())
	}
	if gotPath != "/viewer/world/home" || gotQuery != "" || gotProfile != "portal-living" || gotClient != "RenCrow_PORTAL" || gotHost != strings.TrimPrefix(core.URL, "http://") {
		t.Fatalf("CORE path=%q query=%q profile=%q client=%q host=%q", gotPath, gotQuery, gotProfile, gotClient, gotHost)
	}
	if gotAuthorization != "" || gotCookie != "" || gotWorldToken != "" || gotForwarded != "" || gotVia != "" || gotRealIP != "" {
		t.Fatalf("CORE received browser credentials or forwarding identity: authorization=%q cookie=%q world-token=%q forwarded=%q via=%q real-ip=%q", gotAuthorization, gotCookie, gotWorldToken, gotForwarded, gotVia, gotRealIP)
	}
	if calls.Load() != 1 {
		t.Fatalf("CORE calls=%d, want one accepted request", calls.Load())
	}

	for _, test := range []struct {
		method string
		target string
		want   int
	}{
		{http.MethodPost, "/api/living/world", http.StatusMethodNotAllowed},
		{http.MethodHead, "/api/living/world", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/living/world?actor=mio", http.StatusBadRequest},
		{http.MethodGet, "/api/living/world/other", http.StatusNotFound},
	} {
		rejected := httptest.NewRecorder()
		handler.ServeHTTP(rejected, httptest.NewRequest(test.method, test.target, nil))
		if rejected.Code != test.want {
			t.Errorf("%s %s status=%d, want %d", test.method, test.target, rejected.Code, test.want)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("rejected WORLD requests reached CORE: calls=%d", calls.Load())
	}
}

func TestWorldHomeRouteKeepsPortalAuthentication(t *testing.T) {
	var calls atomic.Int32
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		actor := r.Header.Get(authenticatedActorHeader)
		if actor == "" || actor == "ren@example.test" {
			t.Errorf("CORE actor = %q, want PORTAL hashed authenticated actor", actor)
		}
		if r.Header.Get(tailscaleUserLoginHeader) != "" {
			t.Error("CORE received raw Tailscale identity")
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	cfg := DefaultConfig()
	cfg.CoreURL = core.URL
	cfg.AuthMode = AuthModeTailscaleServe
	cfg.EnableWorldHome = true
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{"/living", "/api/living/world"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("unauthenticated %s status=%d, want 401", target, rec.Code)
		}
	}
	if calls.Load() != 0 {
		t.Fatalf("unauthenticated WORLD view reached CORE: calls=%d", calls.Load())
	}

	req := httptest.NewRequest(http.MethodGet, "/api/living/world", nil)
	req.Header.Set(tailscaleUserLoginHeader, "ren@example.test")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || calls.Load() != 1 {
		t.Fatalf("authenticated WORLD view status=%d CORE calls=%d", rec.Code, calls.Load())
	}
}
