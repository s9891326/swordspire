// Package config 由環境變數讀取伺服器設定。
package config

import (
	"fmt"
	"log/slog"
	"net"
	"strconv"
)

const (
	EnvAddr       = "SWORDSPIRE_ADDR"
	EnvLogLevel   = "SWORDSPIRE_LOG_LEVEL"
	EnvContentDir = "SWORDSPIRE_CONTENT_DIR"
	// EnvDatabaseURL 是 PostgreSQL 連線字串，必填。
	EnvDatabaseURL  = "SWORDSPIRE_DATABASE_URL"
	EnvCookieSecure = "SWORDSPIRE_COOKIE_SECURE"
	// EnvWebDir 是建置好的前端目錄；未設定時伺服器不提供網頁（開發時由 Vite 提供）。
	EnvWebDir = "SWORDSPIRE_WEB_DIR"
	// EnvMetricsAddr 是指標端點的監聽位址，"off" 表示關閉。
	EnvMetricsAddr = "SWORDSPIRE_METRICS_ADDR"

	defaultAddr       = "127.0.0.1:8080"
	defaultContentDir = "content"
	// 指標與遊戲分開監聽，預設只開放本機。
	defaultMetricsAddr = "127.0.0.1:9090"
	metricsOff         = "off"
)

// Config 是伺服器啟動設定。
type Config struct {
	Addr       string
	LogLevel   slog.Level
	ContentDir string // 遊戲內容目錄
	// DatabaseURL 含密碼，不可寫進日誌。
	DatabaseURL  string
	CookieSecure bool   // 登入 cookie 是否加上 Secure
	WebDir       string // 前端靜態檔目錄，空值不提供
	MetricsAddr  string // 指標端點位址，空值不提供
}

// Load 透過 getenv 讀取設定；未設定或空字串時使用預設值。
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Addr: defaultAddr, LogLevel: slog.LevelInfo, ContentDir: defaultContentDir,
		DatabaseURL: getenv(EnvDatabaseURL), CookieSecure: true,
		WebDir: getenv(EnvWebDir), MetricsAddr: defaultMetricsAddr,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("必須設定 %s（PostgreSQL 連線字串）", EnvDatabaseURL)
	}

	if v := getenv(EnvCookieSecure); v != "" {
		secure, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("%s=%q 格式錯誤（可用 true、false）: %w", EnvCookieSecure, v, err)
		}
		cfg.CookieSecure = secure
	}

	if v := getenv(EnvContentDir); v != "" {
		cfg.ContentDir = v
	}

	if v := getenv(EnvAddr); v != "" {
		if err := validateAddr(v); err != nil {
			return Config{}, fmt.Errorf("%s=%q 格式錯誤（應為 host:port）: %w", EnvAddr, v, err)
		}
		cfg.Addr = v
	}

	switch v := getenv(EnvMetricsAddr); v {
	case "":
	case metricsOff:
		cfg.MetricsAddr = ""
	default:
		if err := validateAddr(v); err != nil {
			return Config{}, fmt.Errorf("%s=%q 格式錯誤（應為 host:port 或 off）: %w", EnvMetricsAddr, v, err)
		}
		cfg.MetricsAddr = v
	}

	if v := getenv(EnvLogLevel); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			return Config{}, fmt.Errorf("%s=%q 格式錯誤（可用 debug、info、warn、error）: %w", EnvLogLevel, v, err)
		}
	}

	return cfg, nil
}

func validateAddr(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return fmt.Errorf("port 必須是 0～65535 的數字: %w", err)
	}
	return nil
}
