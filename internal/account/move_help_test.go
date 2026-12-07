package account

import (
	"os"
	"slices"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/narrate"
)

func TestMoveHelp(t *testing.T) {
	c := &content.Content{Skills: map[string]content.Skill{
		"lead": {ID: "lead", Name: "起手"},
	}}
	multi := content.Skill{
		ID: "triple", Name: "三連", AttackType: content.Pierce, Windup: 4, Hits: 3, HitInterval: 2,
		Multiplier: 0.7, SPCost: 20, Recovery: 5, Cooldown: 60, Interruptible: true, Target: content.Single,
		Inflict: &content.Inflict{Status: content.StatusBleed, Chance: 0.25}, ComboFrom: []string{"lead"},
	}
	roar := content.Skill{
		ID: "roar", Name: "咆哮", AttackType: content.Blunt, Windup: 20, Hits: 1, Multiplier: 1,
		Recovery: 10, Parryable: true, Target: content.Area,
	}
	call := roar
	call.Summon = &content.Summon{MonsterID: "pup", Count: 1, Max: 1}

	tests := []struct {
		name string
		got  moveBody
		want []string
	}{
		// 總倍率 2.1 ÷（4＋2×2＋5 tick＝1.3 秒）＝1.615… → 1.62。
		{"多段劍技", skillHelp(c, multi), []string{
			"類型：突・單體", "威力：×0.7，共 3 段，合計 ×2.1（每秒 1.62）", "消耗：SP 20・冷卻 6 秒",
			"時間：出招 0.4 秒・硬直 0.5 秒・每段間隔 0.2 秒", "附加：出血（25%）",
			"打斷：出招中可被打斷", "連擊：可從起手接出", "註：每段都會扣一次目標防禦力",
		}},
		{"怪物招式不列 SP", monsterMoveHelp(roar), []string{
			"類型：打・範圍", "威力：×1（每秒 0.33）", "消耗：無冷卻", "時間：出招 2 秒・硬直 1 秒",
			"附加：無", "打斷：出招中不會被打斷",
		}},
		{"召喚招式沒有倍率", monsterMoveHelp(call), []string{
			"類型：打・範圍", "效果：召喚小怪，不造成傷害", "消耗：無冷卻", "時間：出招 2 秒・硬直 1 秒", "打斷：出招中不會被打斷",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !slices.Equal(tt.got.Lines, tt.want) {
				t.Errorf("Lines = %q，want %q", tt.got.Lines, tt.want)
			}
		})
	}
}

// 招式目錄涵蓋 content/ 的每一招與每把武器的普通攻擊。
func TestMoveCatalogCoversContent(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range moveCatalog(c) {
		if seen[m.ID] || m.Name == "" || m.Description == "" || len(m.Lines) == 0 {
			t.Errorf("招式說明重複或不完整：%+v", m)
		}
		seen[m.ID] = true
	}
	for id := range c.Skills {
		if !seen[id] {
			t.Errorf("缺少招式 %s", id)
		}
	}
	for id := range c.Weapons {
		if !seen[narrate.BasicMoveID(id)] {
			t.Errorf("缺少 %s 的普通攻擊", id)
		}
	}
}
