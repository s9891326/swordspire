// Package migrations 內嵌資料庫的版本化 migration 檔。
//
// 檔名是「四位數版本_說明.sql」，版本從 0001 起連續遞增。
package migrations

import "embed"

// Files 是所有 migration 檔。
//
//go:embed *.sql
var Files embed.FS
