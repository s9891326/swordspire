// Package swordspire 內嵌遊戲內容，供沒有檔案系統的執行環境（瀏覽器的 WASM）使用。
package swordspire

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed content
var files embed.FS

// Content 回傳內嵌的 content 目錄，格式同伺服器讀取的內容目錄。
func Content() (fs.FS, error) {
	sub, err := fs.Sub(files, "content")
	if err != nil {
		return nil, fmt.Errorf("讀取內嵌的遊戲內容: %w", err)
	}
	return sub, nil
}
