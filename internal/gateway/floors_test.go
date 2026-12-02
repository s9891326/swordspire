package gateway

import (
	"os"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// 已解鎖但還沒有內容的起始層暫時不能選；有內容後才出現在清單。
func TestStartFloors(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := &Gateway{content: c}
	for _, unlocked := range []int{0, 1, 6, 11} {
		if got := g.startFloors(unlocked); len(got) != 0 {
			t.Errorf("startFloors(%d) = %v，第 6 層以後尚無內容，want 空", unlocked, got)
		}
	}
	for range 5 { // 假設第 6～10 層已有內容
		c.Rules.Floors = append(c.Rules.Floors, content.Floor{MonsterIDs: []string{"gray_wolf"}})
	}
	for _, tc := range []struct {
		unlocked int
		want     []int
	}{{1, nil}, {5, nil}, {6, []int{6}}, {11, []int{6}}} {
		if got := g.startFloors(tc.unlocked); !slices.Equal(got, tc.want) {
			t.Errorf("startFloors(%d) = %v，want %v", tc.unlocked, got, tc.want)
		}
	}
}
