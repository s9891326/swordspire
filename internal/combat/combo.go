package combat

import (
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// chain 是最近一次打完的劍技與它硬直結束的 tick；被打斷、招架、暈眩或出了別招即清除。
type chain struct {
	skillID string
	end     Tick
}

// comboable 回報 f 現在施放 s 是否為連擊：上一招在 s 的接續清單中，
// 且目前在它硬直結束前 Window tick 到結束的 tick（含兩端）之間。
func (b *Battle) comboable(f *fighter, s Skill) bool {
	window := Tick(b.rules.Combo.Window)
	return window > 0 && f.chain.skillID != "" && slices.Contains(s.ComboFrom, f.chain.skillID) &&
		b.tick >= f.chain.end-window && b.tick <= f.chain.end
}

// windup 回傳 f 現在下指令時實際的前搖：連擊縮短、麻痺延長，至少 1。
func (b *Battle) windup(f *fighter, base Tick, combo bool) Tick {
	t := float64(base)
	if combo {
		t *= b.rules.Combo.WindupMultiplier
	}
	if f.has(content.StatusParalysis) {
		t *= b.rules.Status.Paralysis.WindupMultiplier
	}
	return max(1, Tick(math.Round(t)))
}

// chooseCombo 讓硬直中的自動戰鬥角色決定要不要接續連擊：可接續的劍技中取總倍率最高者，
// 保留防禦用的 SP。需要用道具或不攻擊時不接續。
func (b *Battle) chooseCombo(f *fighter) (Command, bool) {
	if f.mode != ModeAttack {
		return Command{}, false
	}
	enemies := b.opponents(f)
	if len(enemies) == 0 {
		return Command{}, false
	}
	target := priority(enemies)
	reserve := b.rules.Auto.SPReserve
	if target.Phase == PhaseBroken {
		reserve = 0
	}
	c := Command{ActorID: f.ID, Kind: CommandSkill, TargetID: target.ID}
	best := 0.0
	for _, s := range f.Skills {
		total := s.Attack.Multiplier * float64(max(1, s.Attack.Hits))
		if b.comboable(f, s) && b.tick >= f.readyAt[s.ID] && f.SP-s.SPCost >= reserve && total > best {
			c.SkillID, best = s.ID, total
		}
	}
	if c.SkillID == "" {
		return Command{}, false
	}
	if _, ok := b.chooseItem(f); ok {
		return Command{}, false
	}
	return c, true
}

// comboableID 回報 f 現在施放指定劍技是否為連擊。
func (b *Battle) comboableID(f *fighter, skillID string) bool {
	s, ok := f.skill(skillID)
	return ok && b.comboable(f, s)
}
