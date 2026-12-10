package content

import (
	"strings"
	"testing"
)

func TestLoadTrick(t *testing.T) {
	const old = "weight: 3, telegraph: 深吸一口氣, heavy: true}"
	with := func(trick string) string {
		return strings.Replace(bossMonster, old, "weight: 3, telegraph: 深吸一口氣, heavy: true, trick: "+trick+"}", 1)
	}

	c, err := Load(bossFS(with("{chance: 0.3, lead: 8, into: bite}")))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Monsters["king"].Phases[1].Moves[0].Trick; got == nil || *got != (Trick{Chance: 0.3, Lead: 8, Into: "bite"}) {
		t.Errorf("花招 = %+v", got)
	}

	tests := []struct{ name, trick, want string }{
		{"缺機率", "{lead: 8}", "trick.chance: 缺少必填欄位"},
		{"提前量 0", "{chance: 0.3, lead: 0}", "trick.lead"},
		{"提前量不小於前搖", "{chance: 0.3, lead: 99}", "trick.lead: 必須小於招式"},
		{"變成自己", "{chance: 0.3, lead: 8, into: roar}", "trick.into: 必須是另一個招式"},
		{"變成沒有的招", "{chance: 0.3, lead: 8, into: ghost}", `變招目標 "ghost"`},
		{"未知欄位", "{chance: 0.3, lead: 8, extra: 1}", "trick.extra: 未知的欄位"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(bossFS(with(tt.trick)))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("錯誤 =\n%v\n應包含 %q", err, tt.want)
			}
		})
	}
}
