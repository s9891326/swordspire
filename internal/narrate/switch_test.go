package narrate

import (
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// 兩種風格都要看得到切換的接手句與命中標記。
func TestSwitchLines(t *testing.T) {
	c := projectContent(t)
	actors := map[string]Actor{
		"a": {Name: "阿凱", Team: "players"},
		"b": {Name: "小雪", Team: "players"},
		"m": {Name: "灰脊狼", Team: "monsters", MaxHP: 180},
	}
	events := []combat.Event{
		{Kind: combat.EventSwitched, ActorID: "b", TargetID: "a"},
		{Kind: combat.EventHit, ActorID: "b", TargetID: "m", Damage: 41, TargetHP: 100, Switch: true},
	}
	for _, style := range []string{content.StyleMixed, "brief"} {
		lines := New(c, style, "players", actors).Narrate(events)
		if len(lines) != 2 {
			t.Fatalf("%s：%d 行", style, len(lines))
		}
		for _, want := range []string{"阿凱", "小雪", "切換"} {
			if !strings.Contains(lines[0].Text, want) {
				t.Errorf("%s 接手句 %q 缺少 %q", style, lines[0].Text, want)
			}
		}
		if lines[0].Category != Ally || !strings.Contains(lines[1].Text, "切換") {
			t.Errorf("%s：%+v", style, lines)
		}
	}
}
