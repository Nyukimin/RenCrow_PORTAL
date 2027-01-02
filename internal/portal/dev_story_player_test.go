package portal

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDevStoryPlayerIsDisabledByDefault(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.EnableDevStoryPlayer {
		t.Fatal("EnableDevStoryPlayer must be disabled by default")
	}
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"/dev-story-player",
		"/dev-story-player.js",
		"/api/dev-story-player/presentation",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", target, rec.Code)
		}
	}
}

func TestLoadConfigEnablesDevStoryPlayerOnlyWhenRequested(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portal.json")
	data := []byte(`{"enable_dev_story_player":true,"dev_story_player_path":"/tmp/dev-stories"}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.EnableDevStoryPlayer {
		t.Fatal("enable_dev_story_player=true was not loaded")
	}
	if cfg.DevStoryPlayerPath != "/tmp/dev-stories" {
		t.Fatalf("DevStoryPlayerPath = %q, want /tmp/dev-stories", cfg.DevStoryPlayerPath)
	}
}

func TestDevStoryPlayerServesPageAndAssetWhenEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portal.json")
	data := []byte(`{"enable_dev_story_player":true}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dev-story-player", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/dev-story-player status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/html; charset=utf-8", rec.Header().Get("Content-Type"))
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dev-story-player.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/dev-story-player.js status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/javascript; charset=utf-8", rec.Header().Get("Content-Type"))
	}
}

func TestDevStoryPlayerAPIRejectsWhenPathNotConfigured(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portal.json")
	data := []byte(`{"enable_dev_story_player":true}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dev-story-player/presentation", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 when path is empty", rec.Code)
	}
}

func TestDevStoryPlayerAPIReturnsStaticFilesFromDevPath(t *testing.T) {
	tmpDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmpDir, "presentation.json"), []byte(`{"id":"test"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tmpDir, "asset"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmpDir, "asset", "image.png"), []byte("fake-png"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "portal.json")
	data := []byte(`{"enable_dev_story_player":true,"dev_story_player_path":"` + tmpDir + `"}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dev-story-player/presentation.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("presentation.json status = %d, want 200", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dev-story-player/asset/image.png", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("asset/image.png status = %d, want 200", rec.Code)
	}
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dev-story-player/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404", rec.Code)
	}
}

func TestDevStoryPlayerAPIRejectsNonGetMethods(t *testing.T) {
	path := filepath.Join(t.TempDir(), "portal.json")
	data := []byte(`{"enable_dev_story_player":true,"dev_story_player_path":"/tmp"}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/dev-story-player/presentation", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", rec.Code)
	}
}

func TestDevStoryPlayerIsProtectedPath(t *testing.T) {
	if !isProtectedPortalPath("/dev-story-player") {
		t.Error("/dev-story-player should be protected")
	}
	if !isProtectedPortalPath("/dev-story-player.js") {
		t.Error("/dev-story-player.js should be protected")
	}
}

// devStoryPlayerStubOwner は既存owner CLI入口の代わりに使い、受け取ったargvをファイルへ書き、
// 指示されたexit codeで終わる検査用stub（shebang実行でありshell文字列実行ではない）。
func devStoryPlayerStubOwner(t *testing.T, dir string) string {
	t.Helper()
	stub := filepath.Join(dir, "owner-stub.sh")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$OWNER_STUB_ARGS\"\nexit \"${OWNER_STUB_EXIT:-0}\"\n"
	if err := os.WriteFile(stub, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return stub
}

func devStoryPlayerActionHandler(t *testing.T, cfgJSON string) http.Handler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "portal.json")
	if err := os.WriteFile(path, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func postDevStoryPlayerAction(t *testing.T, h http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/dev-story-player/session", strings.NewReader(body)))
	return rec
}

func decodeDevStoryPlayerAction(t *testing.T, rec *httptest.ResponseRecorder) devStoryPlayerActionResult {
	t.Helper()
	var out devStoryPlayerActionResult
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("action response unparsable: %v body=%s", err, rec.Body.String())
	}
	return out
}

// TestDevStoryPlayerSessionActionFailClosedWhenOwnerBinaryNotConfigured はowner結線が未設定のときに
// 実行も書き込みもしないことをpinする（fail closed・推測補完しない）。
func TestDevStoryPlayerSessionActionFailClosedWhenOwnerBinaryNotConfigured(t *testing.T) {
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session")
	h := devStoryPlayerActionHandler(t, `{"enable_dev_story_player":true,"dev_story_player_path":"`+dir+`","dev_story_player_session_file":"`+sessionFile+`"}`)
	rec := postDevStoryPlayerAction(t, h, `{"action":"choose","option_id":"test.option.a"}`)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503 when the owner binary is not configured; body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(sessionFile); !os.IsNotExist(err) {
		t.Fatalf("session file must not be written when fail closed; err=%v", err)
	}
}

// TestDevStoryPlayerSessionActionRejectsUnknownBodyField は要求bodyのschema外fieldを拒否する（fail closed）。
func TestDevStoryPlayerSessionActionRejectsUnknownBodyField(t *testing.T) {
	dir := t.TempDir()
	stub := devStoryPlayerStubOwner(t, dir)
	argsFile := filepath.Join(dir, "argv.txt")
	t.Setenv("OWNER_STUB_ARGS", argsFile)
	t.Setenv("OWNER_STUB_EXIT", "0")
	h := devStoryPlayerActionHandler(t, `{"enable_dev_story_player":true,"dev_story_player_path":"`+dir+`","dev_story_player_session_file":"`+filepath.Join(dir, "session")+`","dev_story_player_owner_binary":"`+stub+`"}`)
	rec := postDevStoryPlayerAction(t, h, `{"action":"choose","option_id":"test.option.a","state":{"current_scene_id":"x"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for a body field outside the request contract; body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(argsFile); !os.IsNotExist(err) {
		t.Fatal("the owner must not be invoked when the request body is rejected")
	}
}

// TestDevStoryPlayerSessionActionRejectsEmptyOptionID はchooseの実値欠落を拒否する（推測補完しない）。
func TestDevStoryPlayerSessionActionRejectsEmptyOptionID(t *testing.T) {
	dir := t.TempDir()
	stub := devStoryPlayerStubOwner(t, dir)
	argsFile := filepath.Join(dir, "argv.txt")
	t.Setenv("OWNER_STUB_ARGS", argsFile)
	t.Setenv("OWNER_STUB_EXIT", "0")
	h := devStoryPlayerActionHandler(t, `{"enable_dev_story_player":true,"dev_story_player_path":"`+dir+`","dev_story_player_session_file":"`+filepath.Join(dir, "session")+`","dev_story_player_owner_binary":"`+stub+`"}`)
	rec := postDevStoryPlayerAction(t, h, `{"action":"choose","option_id":""}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for an empty option_id; body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(argsFile); !os.IsNotExist(err) {
		t.Fatal("the owner must not be invoked when option_id is empty")
	}
}

// TestDevStoryPlayerSessionActionTranscribesOwnerStatus はownerの決定的statusをそのまま転記することをpinする。
// blockedをvalidへ繰り上げず、拒否（rejected/unavailable）は拒否のまま返す。
func TestDevStoryPlayerSessionActionTranscribesOwnerStatus(t *testing.T) {
	for _, c := range []struct {
		exitCode   string
		wantStatus string
		wantCode   int
	}{
		{"0", "valid", http.StatusOK},
		{"2", "rejected", http.StatusBadRequest},
		{"3", "blocked", http.StatusAccepted},
		{"4", "unavailable", http.StatusServiceUnavailable},
	} {
		dir := t.TempDir()
		stub := devStoryPlayerStubOwner(t, dir)
		argsFile := filepath.Join(dir, "argv.txt")
		t.Setenv("OWNER_STUB_ARGS", argsFile)
		t.Setenv("OWNER_STUB_EXIT", c.exitCode)
		h := devStoryPlayerActionHandler(t, `{"enable_dev_story_player":true,"dev_story_player_path":"`+dir+`","dev_story_player_session_file":"`+filepath.Join(dir, "session")+`","dev_story_player_owner_binary":"`+stub+`"}`)
		rec := postDevStoryPlayerAction(t, h, `{"action":"choose","option_id":"test.option.a"}`)
		if rec.Code != c.wantCode {
			t.Fatalf("exit %s status = %d, want %d; body=%s", c.exitCode, rec.Code, c.wantCode, rec.Body.String())
		}
		out := decodeDevStoryPlayerAction(t, rec)
		if out.Status != c.wantStatus {
			t.Fatalf("exit %s status field = %q, want %q", c.exitCode, out.Status, c.wantStatus)
		}
		wantExit, err := strconv.Atoi(c.exitCode)
		if err != nil {
			t.Fatal(err)
		}
		if out.OwnerExitCode != wantExit {
			t.Fatalf("owner_exit_code = %d, want %d (the owner receipt must be transcribed, not upgraded)", out.OwnerExitCode, wantExit)
		}
		argv, err := os.ReadFile(argsFile)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Fields(strings.TrimSpace(string(argv)))
		if len(lines) == 0 || lines[0] != "play" {
			t.Fatalf("choose must call the existing play entry point, argv=%q", strings.TrimSpace(string(argv)))
		}
		if !bytes.Contains(argv, []byte("-choose\ntest.option.a\n")) {
			t.Fatalf("argv must carry the real option_id, got:\n%s", argv)
		}
	}
}

// TestDevStoryPlayerSessionActionResumeUsesExistingOwnerEntry はresumeが既存owner CLI入口
// （resume -package DIR -session FILE）のまま呼ばれることをpinする。
func TestDevStoryPlayerSessionActionResumeUsesExistingOwnerEntry(t *testing.T) {
	dir := t.TempDir()
	stub := devStoryPlayerStubOwner(t, dir)
	argsFile := filepath.Join(dir, "argv.txt")
	sessionFile := filepath.Join(dir, "session")
	t.Setenv("OWNER_STUB_ARGS", argsFile)
	t.Setenv("OWNER_STUB_EXIT", "3")
	h := devStoryPlayerActionHandler(t, `{"enable_dev_story_player":true,"dev_story_player_path":"`+dir+`","dev_story_player_session_file":"`+sessionFile+`","dev_story_player_owner_binary":"`+stub+`"}`)
	rec := postDevStoryPlayerAction(t, h, `{"action":"resume"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202 (blocked stays blocked); body=%s", rec.Code, rec.Body.String())
	}
	argv, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "resume\n-package\n" + dir + "\n-session\n" + sessionFile + "\n"
	if string(argv) != want {
		t.Fatalf("argv =\n%q\nwant\n%q", string(argv), want)
	}
}

// TestDevStoryPlayerSessionGetReadsBackConfiguredSessionFile はUIの loadSession（GET）が使う読み出し契約をpinする。
// sessionはownerが書く実体なので、GETは設定pointer（dev_story_player_session_file）から読み戻すだけとし、
// 未設定・実体非在では状態を創らず404を返す。
func TestDevStoryPlayerSessionGetReadsBackConfiguredSessionFile(t *testing.T) {
	dir := t.TempDir()
	sessionFile := filepath.Join(dir, "session.json")
	const sessionJSON = `{"current_scene_id":"test.scene.a","choices":[{"option_id":"test.option.a","scene_id":"test.scene.a"}],"done":true}`
	if err := os.WriteFile(sessionFile, []byte(sessionJSON+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := devStoryPlayerActionHandler(t, `{"enable_dev_story_player":true,"dev_story_player_path":"`+dir+`","dev_story_player_session_file":"`+sessionFile+`"}`)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dev-story-player/session", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET session status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != sessionJSON {
		t.Fatalf("GET session body = %q, want %q", rec.Body.String(), sessionJSON)
	}

	if err := os.Remove(sessionFile); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dev-story-player/session", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET session（実体非在）status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}

	hUnset := devStoryPlayerActionHandler(t, `{"enable_dev_story_player":true,"dev_story_player_path":"`+dir+`"}`)
	rec = httptest.NewRecorder()
	hUnset.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/dev-story-player/session", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET session（結線未設定）status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}
