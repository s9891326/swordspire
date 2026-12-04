package gateway

import (
	"os"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// 起始關清單是各層已解鎖的 1、11、21……，不含不需解鎖的第 1 關。
func TestStartFloors(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := &Gateway{content: c}
	for _, tc := range []struct {
		unlocked, want []int
	}{{nil, []int{}}, {[]int{1}, []int{}}, {[]int{11}, []int{11}}, {[]int{51, 1}, []int{11, 21, 31, 41, 51, 101}}} {
		if got := g.startFloors(tc.unlocked); !slices.Equal(got, tc.want) {
			t.Errorf("startFloors(%v) = %v，want %v", tc.unlocked, got, tc.want)
		}
	}
}
