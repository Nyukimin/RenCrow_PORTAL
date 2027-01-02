package portal

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

// ModeはPORTALが公開する利用者向け画面種別を表す。
type Mode string

const (
	ModeIdleChat Mode = "idlechat"
	ModeChat     Mode = "chat"
	ModeGames    Mode = "games"
)

// AuthModeはPORTAL入口で利用する認証境界を表す。
type AuthMode string

const (
	AuthModeDisabled       AuthMode = "disabled"
	AuthModeTailscaleServe AuthMode = "tailscale_serve"
)

// ConfigはPORTALプロセスの設定を表す。
type Config struct {
	Listen               string   `json:"listen"`
	CoreURL              string   `json:"core_url"`
	BoardURL             string   `json:"board_url"`
	AuthMode             AuthMode `json:"auth_mode"`
	DefaultMode          Mode     `json:"default_mode"`
	EnabledModes         []Mode   `json:"enabled_modes"`
	EnableWorldPOC       bool     `json:"enable_world_poc"`
	EnableWorldHome      bool     `json:"enable_world_home"`
	EnableDevStoryPlayer bool     `json:"enable_dev_story_player"`
	DevStoryPlayerPath   string   `json:"dev_story_player_path"`

	// DevStoryPlayerOwnerBinary は session owner（StoryPlayer）の既存CLI入口を呼ぶための実行ファイルpath、
	// DevStoryPlayerSessionFile は ownerが書く既存session JSONへのポインタ（PORTALは状態を二重永続化しない）。
	// 既定は空＝無効（fail closed）。dev機能の既定無効は維持し、有効化は既存のconfig/env機構だけを通す。
	DevStoryPlayerOwnerBinary string `json:"dev_story_player_owner_binary"`
	DevStoryPlayerSessionFile string `json:"dev_story_player_session_file"`
}

// DefaultConfigは外部へ意図せず公開しない安全な既定値を返す。
func DefaultConfig() Config {
	return Config{
		Listen:               "127.0.0.1:18791",
		CoreURL:              "http://127.0.0.1:18790",
		AuthMode:             AuthModeDisabled,
		DefaultMode:          ModeIdleChat,
		EnabledModes:         []Mode{ModeIdleChat, ModeChat, ModeGames},
		EnableDevStoryPlayer: false,
	}
}

// LoadConfigは任意のJSON設定を読み、環境変数による上書きを適用する。
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	if strings.TrimSpace(path) != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return Config{}, fmt.Errorf("設定ファイルを読む: %w", err)
		}
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&cfg); err != nil {
			return Config{}, fmt.Errorf("設定ファイルを解析する: %w", err)
		}
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_PORTAL_LISTEN")); value != "" {
		cfg.Listen = value
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_CORE_URL")); value != "" {
		cfg.CoreURL = value
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_BOARD_URL")); value != "" {
		cfg.BoardURL = value
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_PORTAL_AUTH_MODE")); value != "" {
		cfg.AuthMode = AuthMode(value)
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_PORTAL_DEFAULT_MODE")); value != "" {
		cfg.DefaultMode = Mode(value)
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_PORTAL_DEV_STORY_PLAYER_PATH")); value != "" {
		cfg.DevStoryPlayerPath = value
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_PORTAL_DEV_STORY_PLAYER_OWNER_BINARY")); value != "" {
		cfg.DevStoryPlayerOwnerBinary = value
	}
	if value := strings.TrimSpace(os.Getenv("RENCROW_PORTAL_DEV_STORY_PLAYER_SESSION_FILE")); value != "" {
		cfg.DevStoryPlayerSessionFile = value
	}
	cfg = cfg.normalized()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validateは待受先、CORE URL、公開モードを検証する。
func (c Config) Validate() error {
	if strings.TrimSpace(c.Listen) == "" {
		return fmt.Errorf("listenは必須です")
	}
	if _, _, err := net.SplitHostPort(c.Listen); err != nil {
		return fmt.Errorf("listenが不正です: %w", err)
	}
	authMode, ok := canonicalAuthMode(c.AuthMode)
	if !ok {
		return fmt.Errorf("未対応のauth_modeです: %s", c.AuthMode)
	}
	if authMode == AuthModeTailscaleServe && !isLoopbackListen(c.Listen) {
		return fmt.Errorf("auth_mode=tailscale_serveではloopback listenが必要です")
	}
	coreURL, err := url.Parse(strings.TrimSpace(c.CoreURL))
	if err != nil || (coreURL.Scheme != "http" && coreURL.Scheme != "https") || coreURL.Host == "" || coreURL.User != nil {
		return fmt.Errorf("core_urlはuserinfoを含まないhttpまたはhttps URLで指定してください")
	}
	if boardURL := strings.TrimSpace(c.BoardURL); boardURL != "" {
		parsed, err := url.Parse(boardURL)
		if err != nil || !parsed.IsAbs() || !strings.EqualFold(parsed.Scheme, "https") || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" || (parsed.Path != "" && parsed.Path != "/") || strings.ContainsAny(boardURL, "?#") {
			return fmt.Errorf("board_urlはuserinfo、query、fragmentを含まないroot pathのabsolute HTTPS URLで指定してください")
		}
	}
	if len(c.EnabledModes) == 0 {
		return fmt.Errorf("enabled_modesは1件以上必要です")
	}
	defaultMode, ok := canonicalMode(c.DefaultMode)
	if !ok {
		return fmt.Errorf("未対応のmodeです: %s", c.DefaultMode)
	}
	enabled := map[Mode]bool{}
	for _, mode := range c.EnabledModes {
		canonical, ok := canonicalMode(mode)
		if !ok {
			return fmt.Errorf("未対応のmodeです: %s", mode)
		}
		enabled[canonical] = true
	}
	if !enabled[defaultMode] {
		return fmt.Errorf("default_modeはenabled_modesに含めてください")
	}
	return nil
}

func (c Config) modeEnabled(mode Mode) bool {
	canonical, ok := canonicalMode(mode)
	if !ok {
		return false
	}
	for _, enabled := range c.EnabledModes {
		enabledCanonical, enabledOK := canonicalMode(enabled)
		if enabledOK && enabledCanonical == canonical {
			return true
		}
	}
	return false
}

func (c Config) normalized() Config {
	c.BoardURL = strings.TrimSpace(c.BoardURL)
	if authMode, ok := canonicalAuthMode(c.AuthMode); ok {
		c.AuthMode = authMode
	}
	if mode, ok := canonicalMode(c.DefaultMode); ok {
		c.DefaultMode = mode
	}
	modes := make([]Mode, 0, len(c.EnabledModes))
	seen := map[Mode]bool{}
	for _, mode := range c.EnabledModes {
		canonical, ok := canonicalMode(mode)
		if !ok {
			modes = append(modes, mode)
			continue
		}
		if seen[canonical] {
			continue
		}
		seen[canonical] = true
		modes = append(modes, canonical)
	}
	c.EnabledModes = modes
	return c
}

func canonicalAuthMode(mode AuthMode) (AuthMode, bool) {
	switch strings.ToLower(strings.TrimSpace(string(mode))) {
	case string(AuthModeDisabled):
		return AuthModeDisabled, true
	case string(AuthModeTailscaleServe):
		return AuthModeTailscaleServe, true
	default:
		return "", false
	}
}

func isLoopbackListen(listen string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(listen))
	if err != nil || host == "" {
		return false
	}
	if zone := strings.LastIndexByte(host, '%'); zone >= 0 {
		host = host[:zone]
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func canonicalMode(mode Mode) (Mode, bool) {
	switch strings.ToLower(strings.TrimSpace(string(mode))) {
	case "idlechat":
		return ModeIdleChat, true
	case "chat":
		return ModeChat, true
	case "games":
		return ModeGames, true
	default:
		return "", false
	}
}
