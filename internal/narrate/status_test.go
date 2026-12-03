package narrate

import (
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// 兩種風格都要看得到狀態異常與連擊。
func TestStatusAndComboLines(t *testing.T) {
	c := projectContent(t)
	actors := map[string]Actor{
		"a": {Name: "阿凱", Team: "players", MaxHP: 200},
		"m": {Name: "荊棘野豬", Team: "monsters", MaxHP: 300},
	}
	tests := []struct {
		event combat.Event
		want  []string
	}{
		{combat.Event{Kind: combat.EventActionStarted, ActorID: "a", TargetID: "m", Command: combat.CommandSkill, SkillID: "twin_arc", Combo: true}, []string{"阿凱", "雙弧", "連擊"}},
		{combat.Event{Kind: combat.EventStatusApplied, ActorID: "a", TargetID: "m", Status: content.StatusPoison}, []string{"阿凱", "中毒"}},
		{combat.Event{Kind: combat.EventStatusDamage, ActorID: "a", TargetID: "m", Status: content.StatusBleed, Damage: 7, TargetHP: 150}, []string{"出血", "7", "150/200"}},
		{combat.Event{Kind: combat.EventStatusEnded, ActorID: "a", Status: content.StatusParalysis, Cause: combat.CauseCured}, []string{"麻痺", "解除"}},
		{combat.Event{Kind: combat.EventStatusEnded, ActorID: "a", Status: content.StatusPoison, Cause: combat.CauseExpired}, []string{"中毒", "結束"}},
		{combat.Event{Kind: combat.EventStatusEnded, ActorID: "a", Status: content.StatusStun, Cause: combat.CauseWoken}, []string{"阿凱"}},
	}
	for _, style := range []string{content.StyleMixed, content.StyleBrief} {
		for _, tt := range tests {
			lines := New(c, style, "players", actors).Narrate([]combat.Event{tt.event})
			if len(lines) != 1 {
				t.Fatalf("%s %s：%d 行", style, tt.event.Kind, len(lines))
			}
			for _, want := range tt.want {
				if !strings.Contains(lines[0].Text, want) {
					t.Errorf("%s %q 缺少 %q", style, lines[0].Text, want)
				}
			}
		}
	}
}
