package swordspire

import (
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestContent(t *testing.T) {
	fsys, err := Content()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := content.Load(fsys); err != nil {
		t.Fatalf("內嵌的內容無法載入: %v", err)
	}
}
