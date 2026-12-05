package combat

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Mode 是角色的戰鬥模式。
type Mode string

// 戰鬥模式。
const (
	ModeAttack Mode = "attack" // 自動戰鬥
	ModeDefend Mode = "defend" // 自動防禦：不攻擊，防禦機率提高且優先被單體攻擊
)

// Auto 讓引擎依戰鬥模式替參戰者下指令。
type Auto struct {
	Mode    Mode // 出發時選擇的模式
	Agility int
	// 各防禦動作的基礎成功率，依招架、迴避、格擋的順序判定；0 表示不使用該動作。
	ParryChance float64
	DodgeChance float64
	BlockChance float64
	// DodgeBonus 是飾品加在迴避機率上的值，0 到 1；武器不使用迴避（機率為 0）時沒有作用。
	DodgeBonus float64
}

// AutoRules 是自動戰鬥共用的數值。
type AutoRules struct {
	SPReserve     int     // 施放劍技後保留給防禦的 SP
	AgilityChance float64 // 每點敏捷增加的招架與迴避機率
	ReactionCap   float64 // 招架與迴避機率各自的上限
	// 自動防禦模式增加的機率。
	DefendParryBonus float64
	DefendDodgeBonus float64
	DefendBlockBonus float64
	// DefenderTargetChance 是怪物單體攻擊指向自動防禦者的機率。
	DefenderTargetChance float64
	// PotionHPRatio 是自動使用回復道具的 HP 比例門檻，低於它才使用。
	PotionHPRatio float64
	// BleedPotionHPRatio 是出血中使用回復道具止血的 HP 比例門檻。
	BleedPotionHPRatio float64
}

// AutoRulesFromContent 將資料檔的自動戰鬥數值轉成引擎使用的定義。
func AutoRulesFromContent(r content.CombatRules) AutoRules {
	return AutoRules(r.Auto)
}

// CharacterFromContent 依武器補上角色的普通攻擊、劍技、防禦動作與自動戰鬥設定。
// base 提供 ID、隊伍與能力值；skills 需包含武器的所有劍技。
func CharacterFromContent(base Fighter, w content.Weapon, skills map[string]content.Skill, r content.CombatRules, mode Mode, agility int) (Fighter, error) {
	f := base
	f.BasicAttack = Attack{
		Type:          w.BasicAttack.AttackType,
		Multiplier:    w.BasicAttack.Multiplier,
		Windup:        Tick(w.BasicAttack.Windup),
		Recovery:      Tick(w.BasicAttack.Recovery),
		Interruptible: w.BasicAttack.Interruptible,
	}
	f.Skills = nil
	for _, id := range w.SkillIDs {
		def, ok := skills[id]
		if !ok {
			return Fighter{}, fmt.Errorf("武器 %q：找不到招式 %q", w.ID, id)
		}
		f.Skills = append(f.Skills, SkillFromContent(def))
	}
	f.Defenses = DefensesFromContent(r)
	applyAttributes(&f, r.Attributes, agility)
	f.Auto = &Auto{
		Mode:        mode,
		Agility:     agility,
		ParryChance: w.DefenseChance.Parry,
		DodgeChance: w.DefenseChance.Dodge,
		BlockChance: w.DefenseChance.Block,
	}
	return f, nil
}

// applyAttributes 套用力量與敏捷超過基準值的效果：敏捷縮短攻擊的前搖與硬直並提高暴擊率，
// 力量延長招架成功時的破綻。
func applyAttributes(f *Fighter, r content.AttributeRules, agility int) {
	quickness := float64(max(0, agility-r.AgilityBaseline))
	f.CriticalBonus = min(r.CriticalCap, quickness*r.CriticalPerAgility)
	might := float64(max(0, f.Strength-r.StrengthBaseline))
	f.BreakBonus = Tick(min(float64(r.BreakCap), math.Floor(might*r.BreakPerStrength)))

	speed := min(r.SpeedCap, quickness*r.SpeedPerAgility)
	shorten := func(t, minimum Tick) Tick {
		return max(minimum, Tick(math.Round(float64(t)*(1-speed))))
	}
	f.BasicAttack.Windup = shorten(f.BasicAttack.Windup, 1)
	f.BasicAttack.Recovery = shorten(f.BasicAttack.Recovery, 0)
	for i := range f.Skills {
		f.Skills[i].Attack.Windup = shorten(f.Skills[i].Attack.Windup, 1)
		f.Skills[i].Attack.Recovery = shorten(f.Skills[i].Attack.Recovery, 0)
	}
}

// ApplyExtraAttributes 套用精神與幸運在戰鬥中的效果（CHR-07）：精神提高 SP 回復量，幸運提高暴擊率。
// 體力與精神提供的最大 HP、SP 與防禦由呼叫端算進能力值。需在 CharacterFromContent 之後呼叫一次。
func ApplyExtraAttributes(f *Fighter, r content.AttributeRules, spirit, luck int) {
	regen := min(r.SpiritRegenCap, float64(max(0, spirit))*r.SpiritRegen)
	f.SPRegenPct = int(math.Round(regen * 100))
	f.CriticalBonus = min(1, f.CriticalBonus+min(r.LuckCriticalCap, float64(max(0, luck))*r.CriticalPerLuck))
}

// DropMultiplier 回傳幸運讓角色自己的掉落機率乘上的倍率，至少 1。
func DropMultiplier(r content.AttributeRules, luck int) float64 {
	return max(1, min(r.DropMultiplierCap, 1+float64(max(0, luck))*r.DropPerLuck))
}

func (r AutoRules) validate() error {
	if r.SPReserve < 0 {
		return errors.New("保留的 SP 不可為負")
	}
	for _, p := range []float64{r.AgilityChance, r.ReactionCap, r.DefendParryBonus, r.DefendDodgeBonus, r.DefendBlockBonus, r.DefenderTargetChance, r.PotionHPRatio, r.BleedPotionHPRatio} {
		if !within(p, 0, 1) {
			return errors.New("自動戰鬥的機率必須介於 0 到 1")
		}
	}
	return nil
}

func (a Auto) validate() error {
	switch {
	case a.Mode != ModeAttack && a.Mode != ModeDefend:
		return fmt.Errorf("未知的戰鬥模式 %q", a.Mode)
	case a.Agility < 0:
		return errors.New("敏捷不可為負")
	case !within(a.ParryChance, 0, 1) || !within(a.DodgeChance, 0, 1) || !within(a.BlockChance, 0, 1) || !within(a.DodgeBonus, 0, 1):
		return errors.New("防禦機率必須介於 0 到 1")
	}
	return nil
}

// validateModes 要求有自動戰鬥角色的隊伍至少一人使用自動戰鬥模式。
func validateModes(fighters []Fighter) error {
	attacking := map[string]bool{}
	for _, f := range fighters {
		if f.Auto != nil {
			attacking[f.Team] = attacking[f.Team] || f.Auto.Mode == ModeAttack
		}
	}
	for _, f := range fighters {
		if f.Auto != nil && !attacking[f.Team] {
			return fmt.Errorf("隊伍 %q 至少要有一人使用自動戰鬥模式", f.Team)
		}
	}
	return nil
}

// Mode 回傳參戰者目前生效的戰鬥模式；不是自動戰鬥角色或找不到時為空字串。
func (b *Battle) Mode(id string) Mode {
	f, ok := b.byID[id]
	if !ok {
		return ""
	}
	return f.mode
}

// incoming 指向某人的一次攻擊。
type incoming struct {
	attacker *fighter
	seq      int // 攻擊者的第幾次攻擊
}

// winding 回報這次攻擊是否仍在第一段判定前。
func (i incoming) winding() bool {
	return i.ongoing() && i.attacker.Phase == PhaseWindup
}

// ongoing 回報這次攻擊是否還有判定未結算。
func (i incoming) ongoing() bool {
	a := i.attacker
	// seq 只在攻擊被接受時增加，所以要排除同一序號之後的防禦動作。
	return a.seq == i.seq && !a.action.kind.defensive() && a.action.kind != CommandItem && (a.Phase == PhaseWindup || a.Phase == PhaseActive)
}

// pending 是已決定但尚未下指令的防禦。
type pending struct {
	incoming
	kind     CommandKind
	deadline Tick // 下指令的 tick，讓架勢恰好在第一段判定時生效
}

// react 讓被 actor 剛開始的攻擊指向的自動戰鬥角色各自決定防禦。
func (b *Battle) react(actor *fighter) {
	var targets []*fighter
	if actor.action.attack.Area {
		targets = b.opponents(actor)
	} else {
		targets = []*fighter{b.byID[actor.TargetID]}
	}
	for _, t := range targets {
		if t.Auto == nil {
			continue
		}
		kind, windup, ok := b.chooseDefense(t, actor.action.attack)
		if !ok {
			continue
		}
		t.pending = append(t.pending, pending{
			incoming: incoming{attacker: actor, seq: actor.seq},
			kind:     kind,
			deadline: actor.PhaseEnd - windup,
		})
	}
}

// chooseDefense 依招架、迴避、格擋的順序判定。只有能用、對這招有效且 SP 足夠的動作
// 才取一個亂數；全部沒中時回傳 false（硬吃）。
func (b *Battle) chooseDefense(f *fighter, attack Attack) (CommandKind, Tick, bool) {
	rules := b.rules.Auto
	defending := f.mode == ModeDefend
	chance := func(base, bonus, limit float64) float64 {
		if base == 0 {
			return 0
		}
		if defending {
			base += bonus
		}
		return min(limit, base)
	}
	// 敏捷加成只套用在招架與迴避。
	agile := func(base, bonus, extra float64) float64 {
		if base == 0 {
			return 0
		}
		return chance(base+extra+float64(f.Auto.Agility)*rules.AgilityChance, bonus, rules.ReactionCap)
	}
	succeed := func(p float64) bool { return p > 0 && b.rng.Float64() < p }

	d := f.Defenses
	// 麻痺中不能招架與迴避。
	if f.has(content.StatusParalysis) {
		d.Parry, d.Dodge = nil, nil
	}
	if r := d.Parry; r != nil && !attack.Unparryable && f.SP >= r.SPCost &&
		succeed(agile(f.Auto.ParryChance, rules.DefendParryBonus, 0)) {
		return CommandParry, r.Windup, true
	}
	if r := d.Dodge; r != nil && f.SP >= r.SPCost &&
		succeed(agile(f.Auto.DodgeChance, rules.DefendDodgeBonus, f.Auto.DodgeBonus)) {
		return CommandDodge, r.Windup, true
	}
	if blk := d.Block; blk != nil && !attack.Unblockable && f.SP >= 1 &&
		succeed(chance(f.Auto.BlockChance, rules.DefendBlockBonus, 1)) {
		return CommandBlock, blk.Windup, true
	}
	return "", 0, false
}

// command 回傳自動戰鬥角色這個 tick 要下的指令。
func (b *Battle) command(f *fighter) (Command, bool) {
	if f.Auto == nil || f.Phase == PhaseDefeated {
		return Command{}, false
	}
	// 被打斷、已判定或來不及的防禦作廢。
	f.pending = slices.DeleteFunc(f.pending, func(p pending) bool { return !p.winding() || p.deadline < b.tick })

	if f.guarding(CommandBlock) {
		// 架勢中決定格擋的攻擊直接沿用目前的架勢。
		f.pending = slices.DeleteFunc(f.pending, func(p pending) bool {
			if p.kind != CommandBlock {
				return false
			}
			f.holding = append(f.holding, p.incoming)
			return true
		})
		f.holding = slices.DeleteFunc(f.holding, func(i incoming) bool { return !i.ongoing() })
		if len(f.holding) == 0 {
			return Command{ActorID: f.ID, Kind: CommandRelease}, true
		}
		return Command{}, false
	}
	if f.Phase == PhaseRecovery && len(f.pending) == 0 {
		return b.chooseCombo(f)
	}
	if f.Phase != PhaseReady {
		return Command{}, false
	}

	if len(f.pending) > 0 {
		i := slices.IndexFunc(f.pending, func(p pending) bool { return p.deadline == b.tick })
		if i < 0 {
			return Command{}, false // 等待下指令的時機，期間不出招
		}
		p := f.pending[i]
		f.pending = slices.Delete(f.pending, i, i+1)
		// 決定之後 SP 可能被格擋耗掉；不足時硬吃。
		if !f.affords(p.kind) {
			return Command{}, false
		}
		f.holding = f.holding[:0]
		if p.kind == CommandBlock {
			f.holding = append(f.holding, p.incoming)
		}
		return Command{ActorID: f.ID, Kind: p.kind}, true
	}

	// 兩種戰鬥模式都會用道具。
	if c, ok := b.chooseItem(f); ok {
		return c, true
	}
	if f.mode != ModeAttack {
		return Command{}, false
	}
	return b.chooseAttack(f)
}

// affords 回報 f 的 SP 是否足以使用指定的防禦動作。
func (f *fighter) affords(kind CommandKind) bool {
	if kind != CommandBlock && f.has(content.StatusParalysis) {
		return false
	}
	switch kind {
	case CommandParry:
		return f.SP >= f.Defenses.Parry.SPCost
	case CommandDodge:
		return f.SP >= f.Defenses.Dodge.SPCost
	}
	return f.SP >= 1
}

// chooseAttack 依序嘗試：打斷、保留防禦 SP 下總倍率最高的劍技、普通攻擊。
func (b *Battle) chooseAttack(f *fighter) (Command, bool) {
	enemies := b.opponents(f)
	if len(enemies) == 0 {
		return Command{}, false
	}
	if c, ok := b.chooseInterrupt(f, enemies); ok {
		return c, true
	}

	target := priority(enemies)
	reserve := b.rules.Auto.SPReserve
	if target.Phase == PhaseBroken {
		reserve = 0
	}
	c := Command{ActorID: f.ID, Kind: CommandBasicAttack, TargetID: target.ID}
	best := 0.0
	for _, s := range f.Skills {
		total := s.Attack.Multiplier * float64(max(1, s.Attack.Hits))
		if b.tick >= f.readyAt[s.ID] && f.SP-s.SPCost >= reserve && total > best {
			c.Kind, c.SkillID, best = CommandSkill, s.ID, total
		}
	}
	if c.Kind == CommandBasicAttack && f.BasicAttack == (Attack{}) {
		return Command{}, false
	}
	return c, true
}

// chooseInterrupt 找出前搖最短、趕得及打斷某個敵人的招式（含普通攻擊）。不保留 SP。
func (b *Battle) chooseInterrupt(f *fighter, enemies []*fighter) (Command, bool) {
	var vulnerable []*fighter
	var latest Tick // 可打斷的敵人中最晚的判定 tick
	for _, e := range enemies {
		if e.Phase == PhaseWindup && !e.action.kind.defensive() && e.action.attack.Interruptible {
			vulnerable = append(vulnerable, e)
			latest = max(latest, e.PhaseEnd)
		}
	}
	if len(vulnerable) == 0 {
		return Command{}, false
	}

	c := Command{ActorID: f.ID}
	var windup Tick
	consider := func(kind CommandKind, skillID string, w Tick) {
		w = b.windup(f, w, skillID != "" && b.comboableID(f, skillID))
		// 必須早於敵人的判定 tick 命中。
		if b.tick+w < latest && (c.Kind == "" || w < windup) {
			c.Kind, c.SkillID, windup = kind, skillID, w
		}
	}
	if f.BasicAttack != (Attack{}) {
		consider(CommandBasicAttack, "", f.BasicAttack.Windup)
	}
	for _, s := range f.Skills {
		if b.tick >= f.readyAt[s.ID] && f.SP >= s.SPCost {
			consider(CommandSkill, s.ID, s.Attack.Windup)
		}
	}
	if c.Kind == "" {
		return Command{}, false
	}
	vulnerable = slices.DeleteFunc(vulnerable, func(e *fighter) bool { return b.tick+windup >= e.PhaseEnd })
	c.TargetID = priority(vulnerable).ID
	return c, true
}

// priority 依「破綻中 → 召喚出來的小怪與會逃跑的怪物 → HP 比例最低 → 進場順序」挑選目標。enemies 不可為空。
func priority(enemies []*fighter) *fighter {
	return slices.MinFunc(enemies, func(a, b *fighter) int {
		if first := a.urgent(); first != b.urgent() && a.Phase != PhaseBroken && b.Phase != PhaseBroken {
			if first {
				return -1
			}
			return 1
		}

		if broken := a.Phase == PhaseBroken; broken != (b.Phase == PhaseBroken) {
			if broken {
				return -1
			}
			return 1
		}
		// 交叉相乘比較 HP 比例，避免浮點誤差。
		return a.HP*b.MaxHP - b.HP*a.MaxHP
	})
}

// urgent 回報這個敵人是否要優先處理：召喚出來的小怪，或再不打就會逃跑的怪物。
func (f *fighter) urgent() bool { return f.summoner != "" || f.FleeAfter > 0 }

// aim 決定怪物單體招式的目標：有自動防禦者與其他敵人時，先擲骰決定打哪一群，
// 再取該群中仇恨最高者。
func (b *Battle) aim(f *fighter, enemies []*fighter) *fighter {
	var defenders, others []*fighter
	for _, e := range enemies {
		if e.mode == ModeDefend {
			defenders = append(defenders, e)
		} else {
			others = append(others, e)
		}
	}
	if len(defenders) > 0 && len(others) > 0 {
		if b.rng.Float64() < b.rules.Auto.DefenderTargetChance {
			return b.hated(f, defenders)
		}
		return b.hated(f, others)
	}
	return b.hated(f, enemies)
}

// switchModes 在某隊未倒地者只剩自動防禦時，把他們全部改為自動戰鬥。
// 只影響這場戰鬥，不改 Auto.Mode 的原選擇。
func (b *Battle) switchModes() []Event {
	attacking := map[string]bool{}
	for _, f := range b.order {
		if f.mode == ModeAttack && f.Phase != PhaseDefeated {
			attacking[f.Team] = true
		}
	}
	var events []Event
	for _, f := range b.order {
		if f.mode == ModeDefend && f.Phase != PhaseDefeated && !attacking[f.Team] {
			f.mode = ModeAttack
			events = append(events, Event{Tick: b.tick, Kind: EventModeChanged, ActorID: f.ID, Mode: f.mode})
		}
	}
	return events
}
