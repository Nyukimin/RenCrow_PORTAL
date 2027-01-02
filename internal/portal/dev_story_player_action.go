package portal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// devStoryPlayerActionPath はブラウザ発の最小Action（advance／choose／session保存／resume）を
// 受けるdev専用route。既存の /api/dev-story-player prefix 内に置き、/viewer/storyplayer/* 側の
// 未結線（404 pin）はこのunitで変更しない。
const devStoryPlayerActionPath = "/api/dev-story-player/session"

// devStoryPlayerOwnerTimeout は既存owner CLI呼出の上限（失敗はそのまま拒否として返す）。
const devStoryPlayerOwnerTimeout = 15 * time.Second

// devStoryPlayerActionStatusWrite はowner CLIの決定的exit（このrepoのCLI決定的契約: 0=valid 2=rejected
// 3=blocked 4=unavailable）をHTTPへ写像する。blockedはvalidへ繰り上げず、拒否（rejected/unavailable）は
// 拒否のまま返す。この写像は dev_story_player_test.go でpinする。
func devStoryPlayerActionStatusWrite(exitCode int) (string, int) {
	switch exitCode {
	case 0:
		return "valid", http.StatusOK
	case 2:
		return "rejected", http.StatusBadRequest
	case 3:
		return "blocked", http.StatusAccepted
	case 4:
		return "unavailable", http.StatusServiceUnavailable
	default:
		return "unavailable", http.StatusServiceUnavailable
	}
}

// devStoryPlayerActionArgv は既存owner CLIの既存入口のみを使う（新規public CLI・schema追加はしない）。
// argv配列のみで、shell文字列実行はしない。
func devStoryPlayerActionArgv(action, optionID, packageDir, sessionFile string) []string {
	switch action {
	case "choose":
		return []string{"play", "-package", packageDir, "-choose", optionID, "-save", sessionFile}
	case "advance", "save":
		// 既存CLIにadvance専用の入口は無いので、既存の play（選択適用→advance→save）の既存入口を使う。
		return []string{"play", "-package", packageDir, "-save", sessionFile}
	case "resume":
		return []string{"resume", "-package", packageDir, "-session", sessionFile}
	default:
		return nil
	}
}

func (h *handler) serveDevStoryPlayerAction(w http.ResponseWriter, r *http.Request) {
	deny := func(statusWord string, code int, detail string) {
		writeJSON(w, code, devStoryPlayerActionResult{Status: statusWord, Detail: detail})
	}
	// fail closed: 設定されたpathだけが対象。未設定では実行も書き込みもしない。
	packageDir := strings.TrimSpace(h.cfg.DevStoryPlayerPath)
	ownerBinary := strings.TrimSpace(h.cfg.DevStoryPlayerOwnerBinary)
	sessionFile := strings.TrimSpace(h.cfg.DevStoryPlayerSessionFile)
	if packageDir == "" || ownerBinary == "" || sessionFile == "" {
		deny("unavailable", http.StatusServiceUnavailable, "dev story player owner 結線（binary/package/session path）が未設定です")
		return
	}
	if r.URL.RawQuery != "" {
		deny("rejected", http.StatusBadRequest, "unexpected query")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, controlBodyLimit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	var req devStoryPlayerActionRequest
	if err := dec.Decode(&req); err != nil {
		deny("rejected", http.StatusBadRequest, "要求bodyを解析できません（schema外fieldは拒否）: "+err.Error())
		return
	}
	switch req.Action {
	case "choose", "advance", "save", "resume":
	default:
		deny("rejected", http.StatusBadRequest, "未対応のactionです")
		return
	}
	// ブラウザから受け付ける実値は選択値（option_id）のみ。identityは要求bodyから取らない。
	if req.Action == "choose" && strings.TrimSpace(req.OptionID) == "" {
		deny("rejected", http.StatusBadRequest, "chooseにはブラウザが実際に選んだoption_idが必要です")
		return
	}
	if req.Action != "choose" && req.OptionID != "" {
		deny("rejected", http.StatusBadRequest, "このactionはoption_idを受けません")
		return
	}
	argv := devStoryPlayerActionArgv(req.Action, strings.TrimSpace(req.OptionID), packageDir, sessionFile)
	if argv == nil {
		deny("rejected", http.StatusBadRequest, "未対応のactionです")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), devStoryPlayerOwnerTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, ownerBinary, argv...)
	// 既存owner CLIの -snapshot 既定は相対pathのため、owner結線用の作業root（設定binaryのあるdir）を
	// 作業dirに固定する。設定値以外からパスを推測補完はしない。
	cmd.Dir = filepath.Dir(ownerBinary)
	output, err := cmd.CombinedOutput()
	exitCode := cmd.ProcessState.ExitCode()
	if err != nil {
		if ctx.Err() != nil {
			deny("unavailable", http.StatusGatewayTimeout, "owner呼出がタイムアウトしました: "+ctx.Err().Error())
			return
		}
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			deny("unavailable", http.StatusServiceUnavailable, "ownerを起動できませんでした: "+err.Error())
			return
		}
	}
	statusWord, httpCode := devStoryPlayerActionStatusWrite(exitCode)
	result := devStoryPlayerActionResult{
		Action:        req.Action,
		OwnerCommand:  append([]string{ownerBinary}, argv...),
		OwnerExitCode: exitCode,
		Status:        statusWord,
		OwnerOutput:   strings.TrimSpace(string(output)),
	}
	// sessionはownerが書いた既存JSON形式をポインタ（設定path）から読み戻すだけで、PORTALは状態を書かない。
	if data, err := os.ReadFile(sessionFile); err == nil && len(data) > 0 {
		result.Session = json.RawMessage(data)
	}
	writeJSON(w, httpCode, result)
}

// serveDevStoryPlayerSessionRead は GET/HEAD 専用の読み出し経路。sessionはownerが書く実体なので
// PORTALは状態を書かず、設定pointer（dev_story_player_session_file）から読み戻すだけにする。
// 結線未設定・実体非在・空ファイルは状態を創らず404を返す（UI側 loadSession は null 扱いになる）。
func (h *handler) serveDevStoryPlayerSessionRead(w http.ResponseWriter, r *http.Request) {
	sessionFile := strings.TrimSpace(h.cfg.DevStoryPlayerSessionFile)
	if sessionFile == "" {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(sessionFile)
	if err != nil || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(data)
}
