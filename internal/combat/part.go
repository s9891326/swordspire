package combat

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Part 是怪物的可破壞部位：屬性在 Types 內的命中累積部位傷害，達到 MaxHP 即破壞（BOS-06）。
// 破壞後 Seals 的招式不再被怪物 AI 選用，Weaken 的招式傷害乘上倍率。進行中的動作照常完成。
// SummonID 非空時，破壞的當下召喚 SummonCount 隻 SummonID（持有者名下最多 SummonMax 隻）。
type Part struct {
	ID     string
	Name   string
	MaxHP  int
	Types  []content.AttackType
	Seals  []string
	Weaken map[string]float64 // 招式 ID → 傷害倍率，大於 0、小於 1

	SummonID    string
	SummonCount int
	SummonMax   int
}

// PartState 是部位目前的狀態。
type PartState struct {
	ID     string
	Name   string
	HP     int // 剩餘耐久；破壞後為 0
	MaxHP  int
	Broken bool
}

// partFromContent 將資料檔的部位轉成引擎使用的定義。
func partFromContent(p content.Part) Part {
	out := Part{ID: p.ID, Name: p.Name, MaxHP: p.HP, Types: slices.Clone(p.Types), Seals: slices.Clone(p.Seals)}
	if s := p.Summon; s != nil {
		out.SummonID, out.SummonCount, out.SummonMax = s.MonsterID, s.Count, s.Max
	}
	for _, w := range p.Weaken {
		if out.Weaken == nil {
			out.Weaken = map[string]float64{}
		}
		out.Weaken[w.SkillID] = w.Multiplier
	}
	return out
}

func (p Part) validate(skills map[string]bool) error {
	switch {
	case p.ID == "":
		return errors.New("缺少 ID")
	case p.MaxHP < 1:
		return errors.New("耐久必須至少為 1")
	case len(p.Types) == 0:
		return errors.New("至少需要一種屬性")
	}
	for _, s := range p.Seals {
		if !skills[s] {
			return fmt.Errorf("封鎖的招式 %q 不在劍技清單中", s)
		}
	}
	for s, m := range p.Weaken {
		if !skills[s] {
			return fmt.Errorf("削弱的招式 %q 不在劍技清單中", s)
		}
		if !(m > 0 && m < 1) {
			return fmt.Errorf("招式 %q 的削弱倍率必須大於 0、小於 1", s)
		}
	}
	return nil
}

// validateParts 檢查部位設定；全部破壞後每個招式組都要留有可用的招式。
func (f Fighter) validateParts(skills map[string]bool) error {
	if len(f.Parts) > 0 && len(f.Moves) == 0 {
		return errors.New("部位只能用在由 AI 控制的怪物")
	}
	sealed := map[string]bool{}
	seen := map[string]bool{}
	for _, p := range f.Parts {
		if err := p.validate(skills); err != nil {
			return fmt.Errorf("部位 %q：%w", p.ID, err)
		}
		if seen[p.ID] {
			return fmt.Errorf("部位 %q 重複", p.ID)
		}
		seen[p.ID] = true
		for _, s := range p.Seals {
			sealed[s] = true
		}
	}
	groups := [][]Move{f.Moves}
	for _, p := range f.Phases {
		groups = append(groups, p.Moves)
	}
	for _, g := range groups {
		if len(sealed) > 0 && !slices.ContainsFunc(g, func(m Move) bool { return !sealed[m.SkillID] }) {
			return errors.New("全部部位破壞後有招式組沒有可用的招式")
		}
	}
	return nil
}

// validateSummons 檢查召喚招式、召喚部位與被召喚者的範本。
func (f Fighter) validateSummons() error {
	for _, s := range f.Skills {
		a := s.Attack
		if a.SummonID == "" {
			continue
		}
		switch {
		case len(f.Moves) == 0:
			return errors.New("召喚只能用在由 AI 控制的怪物")
		case !a.Area:
			return fmt.Errorf("招式 %q 的召喚必須是範圍招式", s.ID)
		}
		if err := f.validateSummon(a.SummonID, a.SummonCount, a.SummonMax); err != nil {
			return fmt.Errorf("招式 %q：%w", s.ID, err)
		}
	}
	for _, p := range f.Parts {
		if p.SummonID == "" {
			continue
		}
		if err := f.validateSummon(p.SummonID, p.SummonCount, p.SummonMax); err != nil {
			return fmt.Errorf("部位 %q：%w", p.ID, err)
		}
	}
	return nil
}

// validateSummon 檢查一組召喚設定與它的範本。
func (f Fighter) validateSummon(id string, count, limit int) error {
	tpl, ok := f.Summons[id]
	switch {
	case !ok:
		return fmt.Errorf("召喚的 %q 沒有範本", id)
	case count < 1 || limit < count:
		return errors.New("召喚必須符合 1 <= 數量 <= 上限")
	case len(tpl.Summons) > 0:
		return fmt.Errorf("被召喚的 %q 不可再召喚", id)
	}
	tpl.ID, tpl.Team = "summon", f.Team
	if err := tpl.validate(); err != nil {
		return fmt.Errorf("被召喚的 %q：%w", id, err)
	}
	return nil
}

// partState 是 fighter 上單一部位的進度。
type partState struct {
	Part
	hp     int
	broken bool
}

// Parts 回傳指定參戰者各部位的狀態；找不到或沒有部位時為空。
func (b *Battle) Parts(id string) []PartState {
	f, ok := b.byID[id]
	if !ok {
		return nil
	}
	out := make([]PartState, len(f.parts))
	for i, p := range f.parts {
		out[i] = PartState{ID: p.ID, Name: p.Name, HP: p.hp, MaxHP: p.MaxHP, Broken: p.broken}
	}
	return out
}

// Killer 回傳最後一擊擊倒 id 的參戰者 ID；沒有被擊倒或不是被擊倒（例如隨召喚者消失）時為空。
func (b *Battle) Killer(id string) string {
	if f, ok := b.byID[id]; ok {
		return f.killer
	}
	return ""
}

// Fighter 回傳參戰者的設定副本（含戰鬥中召喚的小怪）；找不到時第二個值為 false。
func (b *Battle) Fighter(id string) (Fighter, bool) {
	f, ok := b.byID[id]
	if !ok {
		return Fighter{}, false
	}
	return f.Fighter, true
}

// sealed 回報招式是否被已破壞的部位封鎖。
func (f *fighter) sealed(skillID string) bool {
	for _, p := range f.parts {
		if p.broken && slices.Contains(p.Seals, skillID) {
			return true
		}
	}
	return false
}

// weakened 回傳已破壞的部位對招式傷害的倍率，沒有削弱時為 1。
func (f *fighter) weakened(skillID string) float64 {
	m := 1.0
	for _, p := range f.parts {
		if v, ok := p.Weaken[skillID]; ok && p.broken {
			m *= v
		}
	}
	return m
}

// damageParts 讓 actor 一次命中 target 的傷害累積到屬性相符的部位，回傳剛破壞的部位事件。
// 部位傷害 = 命中傷害 × 招式的部位倍率 × (1 + 超過基準的力量 × 每點加成)，四捨五入、至少 1。
func (b *Battle) damageParts(actor, target *fighter, damage int) []Event {
	var events []Event
	attack := actor.action.attack
	mult := 1 + float64(max(0, actor.Strength-b.rules.StrengthBaseline))*b.rules.PartPerStrength
	if attack.PartMultiplier > 0 {
		mult *= attack.PartMultiplier
	}
	amount := max(1, int(math.Round(float64(damage)*mult)))
	for i := range target.parts {
		p := &target.parts[i]
		if p.broken || !slices.Contains(p.Types, attack.Type) {
			continue
		}
		p.hp = max(0, p.hp-amount)
		if p.hp > 0 {
			continue
		}
		p.broken = true
		e := actor.event(b.tick, EventPartBroken, target.ID)
		e.Part = p.Name
		events = append(events, e)
		if p.SummonID != "" {
			// 召喚事件帶部位名稱，讓戰報和招式召喚分開描述。
			base := Event{Tick: b.tick, Kind: EventSummoned, ActorID: target.ID, Part: p.Name}
			events = append(events, b.spawn(target, base, p.SummonID, p.SummonCount, p.SummonMax)...)
		}
	}
	return events
}

// summon 結算召喚招式的判定：加入 SummonCount 隻小怪，施放者名下存活的不超過 SummonMax。
func (b *Battle) summon(actor *fighter) []Event {
	a := actor.action.attack
	events := b.spawn(actor, actor.event(b.tick, EventSummoned, ""), a.SummonID, a.SummonCount, a.SummonMax)
	return append(events, b.recover(actor)...)
}

// spawn 讓 actor 召喚 count 隻 id，名下存活的不超過 limit；每加入一隻回傳一個以 base 為底的事件。
func (b *Battle) spawn(actor *fighter, base Event, id string, count, limit int) []Event {
	tpl := actor.Summons[id]
	alive := 0
	for _, f := range b.order {
		if f.summoner == actor.ID && f.Phase != PhaseDefeated {
			alive++
		}
	}
	var events []Event
	for range count {
		if alive >= limit {
			break
		}
		alive++
		actor.summoned++
		f := tpl.clone()
		f.ID, f.Team = fmt.Sprintf("%ss%d", actor.ID, actor.summoned), actor.Team
		entry := b.enlist(f)
		entry.summoner = actor.ID
		e := base
		e.TargetID, e.MonsterID, e.TargetHP = f.ID, id, entry.HP
		events = append(events, e)
	}
	return events
}

// dismiss 讓召喚者已倒地的小怪一併消失，視同倒地；不算被任何人擊倒。
func (b *Battle) dismiss() []Event {
	var events []Event
	for _, f := range b.order {
		if f.summoner == "" || f.Phase == PhaseDefeated || b.byID[f.summoner].Phase != PhaseDefeated {
			continue
		}
		f.State = State{SP: f.SP, Phase: PhaseDefeated}
		events = append(events, Event{Tick: b.tick, Kind: EventDefeated, ActorID: f.ID})
	}
	return events
}

// clone 回傳可獨立使用的副本；範本與戰鬥中的參戰者不共用任何 slice 或 map。
func (f Fighter) clone() Fighter {
	f.Weaknesses = slices.Clone(f.Weaknesses)
	f.Skills = slices.Clone(f.Skills)
	f.Defenses = f.Defenses.clone()
	f.Moves = slices.Clone(f.Moves)
	f.Phases = f.clonePhases()
	f.Enrage = clonePointer(f.Enrage)
	f.Items = slices.Clone(f.Items)
	f.Auto = clonePointer(f.Auto)
	f.Carry = clonePointer(f.Carry)
	f.ParryBoost = clonePointer(f.ParryBoost)
	f.Parts = slices.Clone(f.Parts)
	f.Gear = clonePointer(f.Gear)
	f.Immune = slices.Clone(f.Immune)
	return f
}

// SummonsFromContent 讀取怪物 m 的召喚招式與召喚部位，把被召喚的怪物範本加入 f。
func SummonsFromContent(f *Fighter, m content.Monster, c *content.Content) error {
	groups := [][]content.Move{m.Moves}
	for _, p := range m.Phases {
		groups = append(groups, p.Moves)
	}
	var summons []*content.Summon
	for _, g := range groups {
		for _, mv := range g {
			summons = append(summons, c.Skills[mv.SkillID].Summon)
		}
	}
	for _, p := range m.Parts {
		summons = append(summons, p.Summon)
	}
	for _, s := range summons {
		if s == nil {
			continue
		}
		if _, ok := f.Summons[s.MonsterID]; ok {
			continue
		}
		def, ok := c.Monsters[s.MonsterID]
		if !ok {
			return fmt.Errorf("怪物 %q：找不到召喚的怪物 %q", m.ID, s.MonsterID)
		}
		tpl, err := MonsterFromContent(def, c.Skills, "", f.Team)
		if err != nil {
			return fmt.Errorf("怪物 %q 召喚的 %q：%w", m.ID, def.ID, err)
		}
		if f.Summons == nil {
			f.Summons = map[string]Fighter{}
		}
		f.Summons[def.ID] = tpl
	}
	return nil
}
