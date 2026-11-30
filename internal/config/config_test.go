package config

import (
	"log/slog"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    Config
		wantErr string
	}{
		{
			name: "預設值",
			want: Config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, ContentDir: "content"},
		},
		{
			name: "自訂值",
			env:  map[string]string{EnvAddr: ":9000", EnvLogLevel: "debug", EnvContentDir: "/srv/content"},
			want: Config{Addr: ":9000", LogLevel: slog.LevelDebug, ContentDir: "/srv/content"},
		},
		{
			name: "log 等級不分大小寫",
			env:  map[string]string{EnvLogLevel: "WARN"},
			want: Config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelWarn, ContentDir: "content"},
		},
		{name: "缺少 port", env: map[string]string{EnvAddr: "localhost"}, wantErr: EnvAddr},
		{name: "port 非數字", env: map[string]string{EnvAddr: ":http"}, wantErr: EnvAddr},
		{name: "port 超出範圍", env: map[string]string{EnvAddr: ":65536"}, wantErr: EnvAddr},
		{name: "未知 log 等級", env: map[string]string{EnvLogLevel: "loud"}, wantErr: EnvLogLevel},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Load(func(k string) string { return tt.env[k] })
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v，應提到 %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %+v，want %+v", got, tt.want)
			}
		})
	}
}
