package gateway

import (
	"os"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// 起始層清單只含已解鎖且有內容的層：第 15 層 BOSS 解鎖的第 16 層沒有內容，不列出。
func TestStartFloors(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := &Gateway{content: c}
	for _, tc := range []struct {
		unlocked int
		want     []int
	}{{0, nil}, {1, nil}, {5, nil}, {6, []int{6}}, {11, []int{6, 11}}, {16, []int{6, 11}}} {
		if got := g.startFloors(tc.unlocked); !slices.Equal(got, tc.want) {
			t.Errorf("startFloors(%d) = %v，want %v", tc.unlocked, got, tc.want)
		}
	}
}
