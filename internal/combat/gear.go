package combat

import "errors"

// Gear 是參戰者主手武器的耐久與碎裂後的拳頭設定（CRF-10、CBT-23）。
// Fighter.Gear 為 nil 的參戰者（怪物）沒有耐久。
type Gear struct {
	// Durability 是進場時武器的剩餘耐久，至少 1。
	Durability int
	// Unarmed 是同一位角色沒有武器時的能力；武器碎裂時引擎改用這些數值。
	Unarmed Unarmed
}

// Unarmed 是角色沒有主手武器時的戰鬥能力：武器提供的攻擊、力量、敏捷與防禦都已移除，
// 普通攻擊是拳頭，沒有劍技。其他欄位（HP、SP、副手與飾品的效果）不變。
type Unarmed struct {
	Attack        int
	Strength      int
	Defense       int
	CriticalBonus float64
	BreakBonus    Tick
	BasicAttack   Attack
	// Agility 與三種自動防禦的基礎機率，用於 Fighter.Auto。
	Agility     int
	ParryChance float64
	DodgeChance float64
	BlockChance float64
}

func (g Gear) validate() error {
	switch {
	case g.Durability < 1:
		return errors.New("武器耐久必須至少 1")
	case g.Unarmed.Attack < 0 || g.Unarmed.Strength < 0 || g.Unarmed.Defense < 0 || g.Unarmed.Agility < 0:
		return errors.New("徒手的攻擊、力量、防禦與敏捷不可為負")
	case !within(g.Unarmed.CriticalBonus, 0, 1) || g.Unarmed.BreakBonus < 0:
		return errors.New("徒手的暴擊率加成需介於 0 到 1、破綻加成不可為負")
	}
	if err := g.Unarmed.BasicAttack.validate(); err != nil {
		return errors.New("徒手的普通攻擊：" + err.Error())
	}
	return nil
}

// wear 在 actor 的指令被接受時消耗武器耐久；skill 為 nil 代表普通攻擊。
func (b *Battle) wear(actor *fighter, skill *Skill) {
	if actor.Gear == nil || actor.unarmed {
		return
	}
	amount := b.rules.BasicWear
	if skill != nil {
		amount = b.rules.SkillWear
		if skill.Wear > 0 {
			amount = skill.Wear
		}
	}
	actor.durability = max(0, actor.durability-amount)
}

// shatter 讓耐久歸零、且已打完動作（或已倒地）的角色的武器碎裂：永久消失，改用拳頭。
// 動作進行中（前搖與多段判定）仍使用這把武器。
func (b *Battle) shatter() []Event {
	var events []Event
	for _, f := range b.order {
		if f.Gear == nil || f.unarmed || f.durability > 0 || f.Phase == PhaseWindup || f.Phase == PhaseActive {
			continue
		}
		f.unarmed = true
		u := f.Gear.Unarmed
		f.Attack, f.Strength, f.Defense = u.Attack, u.Strength, u.Defense
		f.CriticalBonus, f.BreakBonus = u.CriticalBonus, u.BreakBonus
		f.BasicAttack = u.BasicAttack
		f.Skills = nil
		clear(f.readyAt)
		f.chain = chain{}
		if f.Auto != nil {
			f.Auto.Agility = u.Agility
			f.Auto.ParryChance, f.Auto.DodgeChance, f.Auto.BlockChance = u.ParryChance, u.DodgeChance, u.BlockChance
		}
		events = append(events, Event{Tick: b.tick, Kind: EventWeaponBroken, ActorID: f.ID})
	}
	return events
}

// Durability 回傳參戰者目前武器的剩餘耐久，以及武器是否已碎裂；沒有耐久的參戰者回傳 0、false。
func (b *Battle) Durability(id string) (durability int, broken bool) {
	f, ok := b.byID[id]
	if !ok || f.Gear == nil {
		return 0, false
	}
	return f.durability, f.unarmed || f.durability == 0
}
