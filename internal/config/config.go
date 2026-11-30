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

	defaultAddr       = "127.0.0.1:8080"
	defaultContentDir = "content"
)

// Config 是伺服器啟動設定。
type Config struct {
	Addr       string
	LogLevel   slog.Level
	ContentDir string // 遊戲內容目錄
}

// Load 透過 getenv 讀取設定；未設定或空字串時使用預設值。
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{Addr: defaultAddr, LogLevel: slog.LevelInfo, ContentDir: defaultContentDir}

	if v := getenv(EnvContentDir); v != "" {
		cfg.ContentDir = v
	}

	if v := getenv(EnvAddr); v != "" {
		if err := validateAddr(v); err != nil {
			return Config{}, fmt.Errorf("%s=%q 格式錯誤（應為 host:port）: %w", EnvAddr, v, err)
		}
		cfg.Addr = v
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
