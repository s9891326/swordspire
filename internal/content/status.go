package content

import (
	"slices"
	"strings"
)

// Status 是狀態異常（CBT-13）。
type Status string

// 狀態異常。
const (
	StatusPoison    Status = "poison"    // 中毒：持續傷害，用解毒藥解除
	StatusBleed     Status = "bleed"     // 出血：持續傷害，回復道具可止血
	StatusParalysis Status = "paralysis" // 麻痺：前搖變長，不能招架與迴避，用舒筋藥解除
	StatusStun      Status = "stun"      // 暈眩：不能行動，受到下一次打擊時清醒
)

// Statuses 依固定順序列出所有狀態異常。
var Statuses = []Status{StatusPoison, StatusBleed, StatusParalysis, StatusStun}

// Name 回傳狀態異常的顯示名稱。
func (s Status) Name() string {
	switch s {
	case StatusPoison:
		return "中毒"
	case StatusBleed:
		return "出血"
	case StatusParalysis:
		return "麻痺"
	case StatusStun:
		return "暈眩"
	}
	return string(s)
}

// StatusRules 是狀態異常的共用數值；Duration 為 0 表示沒有設定該狀態。時間單位是 tick。
type StatusRules struct {
	Poison    Dot
	Bleed     Dot
	Paralysis Paralysis
	Stun      Stun
}

// Dot 是持續傷害：每隔 Interval 造成施加者（攻擊力 + 力量 × 2）× DamageRatio 的傷害，無視防禦。
type Dot struct {
	Duration    int
	Interval    int
	DamageRatio float64
}

// Paralysis 是麻痺的數值。
type Paralysis struct {
	Duration         int
	WindupMultiplier float64 // 麻痺中下指令的招式前搖倍率，至少 1
}

// Stun 是暈眩的數值。
type Stun struct {
	Duration int
	Immunity int // 暈眩結束後這段時間內不會再次暈眩
}

// ComboRules 是連擊（CBT-14）的數值；Window 為 0 表示沒有連擊。
type ComboRules struct {
	Window           int     // 硬直結束前這麼多 tick 內（含結束的 tick）可接續
	WindupMultiplier float64 // 接續招式的前搖倍率，大於 0、小於 1
}

// Inflict 是招式命中時施加的狀態異常。
type Inflict struct {
	Status Status
	Chance float64
}

// status 讀取狀態異常名稱。
func (o *object) status(key string) Status {
	s := Status(o.str(key))
	if s != "" && !slices.Contains(Statuses, s) {
		o.failField(key, "未知的狀態異常 %q（可用 %s）", s, statusNames())
		return ""
	}
	return s
}

// statusList 讀取不重複的狀態異常清單；省略時為空。
func (o *object) statusList(key string) []Status {
	var out []Status
	for _, e := range o.optionalList(key) {
		s := Status(e.str())
		switch {
		case s == "":
		case !slices.Contains(Statuses, s):
			e.fail("未知的狀態異常 %q（可用 %s）", s, statusNames())
		case slices.Contains(out, s):
			e.fail("重複的狀態異常 %q", s)
		default:
			out = append(out, s)
		}
	}
	return out
}

func statusNames() string {
	names := make([]string, len(Statuses))
	for i, s := range Statuses {
		names[i] = string(s)
	}
	return strings.Join(names, "、")
}

// parseStatusRules 讀取狀態異常數值；整段省略時沒有任何狀態。
func parseStatusRules(parent *object, key string) StatusRules {
	o := parent.optionalObject(key)
	if o == nil {
		return StatusRules{}
	}
	defer o.done()
	dot := func(key string) Dot {
		d := o.object(key)
		if d == nil {
			return Dot{}
		}
		defer d.done()
		return Dot{Duration: d.integer("duration", 1), Interval: d.integer("interval", 1), DamageRatio: d.positive("damage_ratio")}
	}
	r := StatusRules{Poison: dot("poison"), Bleed: dot("bleed")}
	if p := o.object("paralysis"); p != nil {
		r.Paralysis = Paralysis{Duration: p.integer("duration", 1), WindupMultiplier: p.positive("windup_multiplier")}
		if r.Paralysis.WindupMultiplier > 0 && r.Paralysis.WindupMultiplier < 1 {
			p.failField("windup_multiplier", "必須至少為 1")
		}
		p.done()
	}
	if s := o.object("stun"); s != nil {
		r.Stun = Stun{Duration: s.integer("duration", 1), Immunity: s.integer("immunity", 0)}
		s.done()
	}
	return r
}

// parseComboRules 讀取連擊數值；整段省略時沒有連擊。
func parseComboRules(parent *object, key string) ComboRules {
	o := parent.optionalObject(key)
	if o == nil {
		return ComboRules{}
	}
	defer o.done()
	r := ComboRules{Window: o.integer("window", 1), WindupMultiplier: o.ratio("windup_multiplier")}
	if r.WindupMultiplier <= 0 || r.WindupMultiplier >= 1 {
		o.failField("windup_multiplier", "必須大於 0、小於 1")
	}
	return r
}

// parseCombatExtras 讀取招式的狀態異常與連擊設定。
func parseCombatExtras(o *object, s *Skill) {
	if in := o.optionalObject("inflict"); in != nil {
		s.Inflict = &Inflict{Status: in.status("status"), Chance: in.chance("chance")}
		in.done()
	}
	for _, e := range o.optionalList("combo_from") {
		from, where := e.str(), e
		if from == "" {
			continue
		}
		if slices.Contains(s.ComboFrom, from) {
			e.fail("重複的招式 %q", from)
			continue
		}
		s.ComboFrom = append(s.ComboFrom, from)
		o.l.late = append(o.l.late, func(c *Content) {
			if _, ok := c.Skills[from]; !ok {
				where.fail("找不到招式 %q", from)
			}
		})
	}
}
