// Package narrate 把戰鬥引擎的結構化事件轉成指定風格的戰報文字。
//
// 風格只改變句子：相同的事件序列在任何風格下得到相同的行順序、分類與數值。
// 句型依同一種事件的出現次序輪用，不取亂數，因此從頭重播會得到相同文字。
// Narrator 不可供多個 goroutine 同時使用。
package narrate

import (
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// Category 是戰報行的分類。
type Category string

// 戰報分類。
const (
	Ally    Category = "ally"    // 我方
	Enemy   Category = "enemy"   // 敵方
	Warning Category = "warning" // 警告
	System  Category = "system"  // 系統
)

// Tag 是戰報行的結構化標記，供畫面篩選重點與加強樣式；一行可以有多個。
type Tag string

// 戰報標記。
const (
	TagTelegraph Tag = "telegraph" // 預兆
	TagParry     Tag = "parry"     // 招架
	TagDodge     Tag = "dodge"     // 迴避
	TagInterrupt Tag = "interrupt" // 打斷
	TagBroken    Tag = "broken"    // 破綻與破防
	TagSwitch    Tag = "switch"    // 切換
	TagCritical  Tag = "critical"  // 暴擊
	TagDefeated  Tag = "defeated"  // 倒地
	TagRevived   Tag = "revived"   // 起身與復活
	TagPhase     Tag = "phase"     // BOSS 階段轉換
	TagEnrage    Tag = "enrage"    // 狂暴
	TagWeapon    Tag = "weapon"    // 武器碎裂
	TagClear     Tag = "clear"     // 過關
	TagWipe      Tag = "wipe"      // 全滅
	TagStage     Tag = "stage"     // 開始新的一關，畫面顯示成分隔標題
)

// EffectKind 是參戰者卡片上浮出的效果種類。
type EffectKind string

// 卡片效果。
const (
	EffectDamage   EffectKind = "damage"   // 受到傷害
	EffectCritical EffectKind = "critical" // 受到暴擊
	EffectBlocked  EffectKind = "blocked"  // 格擋減傷後受到的傷害
	EffectHeal     EffectKind = "heal"     // 回復 HP
	EffectParry    EffectKind = "parry"    // 招架成功
	EffectDodge    EffectKind = "dodge"    // 迴避成功
)

// Effect 是一行戰報在參戰者卡片上的效果：TargetID 是顯示效果的參戰者，Amount 是傷害或回復量。
type Effect struct {
	TargetID string
	Kind     EffectKind
	Amount   int
}

// effect 回傳事件在卡片上的效果；沒有時回傳 nil。
func effect(e combat.Event) *Effect {
	switch e.Kind {
	case combat.EventHit:
		if e.Damage <= 0 {
			return nil
		}
		kind := EffectDamage
		switch {
		case e.Critical:
			kind = EffectCritical
		case e.Blocked:
			kind = EffectBlocked
		}
		return &Effect{TargetID: e.TargetID, Kind: kind, Amount: e.Damage}
	case combat.EventStatusDamage:
		if e.Damage <= 0 {
			return nil
		}
		return &Effect{TargetID: e.ActorID, Kind: EffectDamage, Amount: e.Damage}
	case combat.EventItemUsed:
		if e.Healed <= 0 {
			return nil
		}
		return &Effect{TargetID: e.TargetID, Kind: EffectHeal, Amount: e.Healed}
	case combat.EventParried:
		return &Effect{TargetID: e.TargetID, Kind: EffectParry}
	case combat.EventDodged:
		return &Effect{TargetID: e.TargetID, Kind: EffectDodge}
	}
	return nil
}

// Actor 是戰報需要的參戰者資料。
type Actor struct {
	Name        string
	Team        string
	MaxHP       int
	BasicMotion string // 普通攻擊的動作描述，沒有普通攻擊時為空
	BasicMove   string // 普通攻擊的招式 ID（BasicMoveID），沒有說明卡時為空
}

// BasicMoveID 是武器普通攻擊在招式說明中的 ID。
func BasicMoveID(weaponID string) string { return "basic:" + weaponID }

// Line 是一行戰報。
type Line struct {
	Seq      int // 對應事件在整場戰鬥中的序號，從 1 起算
	Tick     combat.Tick
	Category Category
	Text     string
	Tags     []Tag
	// DamageAt 與 DamageLen 是傷害數字在 Text 中的位置，以 UTF-16 碼元計（與瀏覽器字串一致）；
	// 沒有傷害數字時 DamageLen 為 0。
	DamageAt  int
	DamageLen int
	// MoveID 是這行提到的招式，MoveAt 是招式名稱在 Text 中每次出現的位置、MoveLen 是長度
	// （UTF-16 碼元）；沒有提到招式名稱時 MoveID 為空。
	MoveID  string
	MoveAt  []int
	MoveLen int
	// Effect 是這行在參戰者卡片上的效果；沒有時為 nil。
	Effect *Effect
}

// Narrator 依序把一場戰鬥的事件轉成戰報。切換風格時以新的 Narrator 從第一個事件重播。
type Narrator struct {
	content *content.Content
	style   string
	team    string // 玩家的隊伍
	actors  map[string]Actor
	seq     int
	used    map[string]int // 模板鍵 → 已使用次數
}

// New 建立一場戰鬥的 Narrator。style 不存在時使用混合風格；
// team 是玩家的隊伍，actors 以參戰者 ID 索引。
func New(c *content.Content, style, team string, actors map[string]Actor) *Narrator {
	return &Narrator{content: c, style: style, team: team, actors: actors, used: map[string]int{}}
}

// SetActors 換用另一組參戰者資料，供接續的事件使用；句型的輪用次序不變。
func (n *Narrator) SetActors(actors map[string]Actor) { n.actors = actors }

// Narrate 接續先前的事件，回傳這批事件的戰報。
// 恢復可行動、指令被拒絕、迴避與招架的起手不產生文字。
func (n *Narrator) Narrate(events []combat.Event) []Line {
	var lines []Line
	for _, e := range events {
		n.seq++
		key, category, values := n.describe(e)
		if key == "" {
			continue
		}
		text := n.content.Template(n.style, key, n.used[key])
		n.used[key]++
		line := Line{Seq: n.seq, Tick: e.Tick, Category: category, Text: fill(text, values), Tags: n.tags(e), Effect: effect(e)}
		if before, _, ok := strings.Cut(text, "{damage}"); ok && e.Damage > 0 {
			line.DamageAt = utf16Len(fill(before, values))
			line.DamageLen = len(values["damage"])
		}
		if id := n.moveID(e); id != "" {
			parts := strings.Split(text, "{skill}")
			for i := 1; i < len(parts); i++ {
				before := strings.Join(parts[:i], "{skill}")
				line.MoveID, line.MoveLen = id, utf16Len(values["skill"])
				line.MoveAt = append(line.MoveAt, utf16Len(fill(before, values)))
			}
		}
		lines = append(lines, line)
	}
	return lines
}

// moveID 是事件所用招式的 ID；道具不是招式。
func (n *Narrator) moveID(e combat.Event) string {
	switch {
	case e.ItemID != "":
		return ""
	case e.SkillID == "":
		return n.actors[e.ActorID].BasicMove
	}
	if _, ok := n.content.Skills[e.SkillID]; !ok {
		return ""
	}
	return e.SkillID
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

// describe 決定事件使用的模板鍵、分類與代換值；不需要文字時鍵為空。
// 迴避與招架以防守方為 {actor}、出招方為 {target}。
func (n *Narrator) describe(e combat.Event) (key string, category Category, values map[string]string) {
	subject, object := e.ActorID, e.TargetID
	switch e.Kind {
	case combat.EventActionStarted:
		switch {
		case e.Command == combat.CommandBlock:
			key = "block_start"
		case e.Command == combat.CommandItem:
			key = "item_start"
		case e.Command != combat.CommandBasicAttack && e.Command != combat.CommandSkill:
			return "", "", nil
		case e.Telegraph != "":
			key, category = "telegraph", Warning
		case e.Combo:
			key = "combo_start"
		default:
			key = "attack_start"
		}
	case combat.EventHit:
		key = "hit"
		if e.Blocked {
			key = "hit_blocked"
		}
	case combat.EventMissed:
		key = "missed"
		if e.TargetID == "" {
			key = "missed_area"
		}
	case combat.EventDodged:
		key, subject, object = "dodged", e.TargetID, e.ActorID
	case combat.EventParried:
		key, subject, object = "parried", e.TargetID, e.ActorID
	case combat.EventInterrupted:
		key, category = "interrupted", n.side(e.TargetID)
	case combat.EventBroken:
		key, category = "broken", n.setback(e.ActorID)
	case combat.EventGuardBroken:
		key, category = "guard_broken", n.setback(e.ActorID)
	case combat.EventDefeated:
		key, category = "defeated", n.setback(e.ActorID)
	case combat.EventSwitched:
		key = "switched"
	case combat.EventGuardReleased:
		key = "guard_released"
	case combat.EventItemUsed:
		key = "item_heal"
		if item := n.content.Items[e.ItemID]; item.Consumable != nil && item.Consumable.Effect == content.EffectRevive {
			key = "item_revive"
		}
	case combat.EventRevived:
		key, category = "revived", System
	case combat.EventPhaseChanged:
		key, category = "phase_change", Warning
	case combat.EventEnraged:
		key, category = "enrage", Warning
	case combat.EventFeinted:
		key, category = "feinted", Warning
	case combat.EventShifted:
		key, category = "shifted", Warning
	case combat.EventWeaponBroken:
		key, category = "weapon_broken", Warning
	case combat.EventPartBroken:
		key, category = "part_broken", System
	case combat.EventSummoned:
		key, category = "summoned", Warning
		if e.Part != "" {
			key = "part_summoned"
		}
	case combat.EventFled:
		key, category = "fled", System
	case combat.EventLastHit:
		key, category = "last_hit", System
	case combat.EventStatusApplied:
		key, category = "status_applied", n.setback(e.ActorID)
	case combat.EventStatusDamage:
		key, category = "status_damage", n.setback(e.ActorID)
	case combat.EventStatusEnded:
		key = "status_" + string(e.Cause)
	case combat.EventModeChanged:
		key, category = "mode_changed", System
	case combat.EventStageStarted:
		layer, stage := n.content.Rules.Tower.Split(e.Floor)
		return "stage_start", System, map[string]string{"layer": strconv.Itoa(layer), "stage": strconv.Itoa(stage)}
	case combat.EventStage:
		stage := n.content.Events[e.StageEventID]
		category = System
		if stage.Kind == content.EventTrap {
			category = Warning
		}
		return "stage_" + string(stage.Kind), category, map[string]string{"line": stage.Line}
	case combat.EventBattleEnded:
		key, category = "wipe", System
		if e.Team == n.team {
			key = "victory"
		}
		return key, category, nil
	default:
		return "", "", nil
	}
	if category == "" {
		category = n.side(subject)
	}

	// 招式與動作描述一律屬於出招方，也就是事件的 ActorID。
	skill, motion := n.label("label_basic_attack"), n.actors[e.ActorID].BasicMotion
	if s, ok := n.content.Skills[e.SkillID]; ok {
		skill, motion = s.Name, s.Motion
	}
	// 道具沒有動作描述，名稱填在招式的位置。
	if item, ok := n.content.Items[e.ItemID]; ok {
		skill, motion = item.Name, ""
	}
	target := n.label("label_area")
	if object != "" {
		target = n.name(object)
	}
	// 起身事件的 HP 屬於行動者，其他事件屬於目標。
	hpOwner := e.TargetID
	if e.Kind == combat.EventRevived || e.Kind == combat.EventStatusDamage {
		hpOwner = e.ActorID
	}
	marks := ""
	if e.Critical {
		marks += n.label("label_critical")
	}
	if e.Weakness {
		marks += n.label("label_weakness")
	}
	if e.Switch {
		marks += n.label("label_switch")
	}
	return key, category, map[string]string{
		"actor":     n.name(subject),
		"target":    target,
		"skill":     skill,
		"motion":    motion,
		"damage":    strconv.Itoa(e.Damage),
		"heal":      strconv.Itoa(e.Healed),
		"hp":        strconv.Itoa(e.TargetHP),
		"max_hp":    strconv.Itoa(n.actors[hpOwner].MaxHP),
		"telegraph": e.Telegraph,
		"line":      e.Line,
		"part":      e.Part,
		"status":    n.statusName(e.Status),

		"marks": marks,
	}
}

// tags 回傳事件的戰報標記；只用於會產生文字的事件。
func (n *Narrator) tags(e combat.Event) []Tag {
	switch e.Kind {
	case combat.EventActionStarted:
		if e.Telegraph != "" {
			return []Tag{TagTelegraph}
		}
	case combat.EventHit:
		var tags []Tag
		if e.Critical {
			tags = append(tags, TagCritical)
		}
		if e.Switch {
			tags = append(tags, TagSwitch)
		}
		return tags
	case combat.EventParried:
		return []Tag{TagParry}
	case combat.EventDodged:
		return []Tag{TagDodge}
	case combat.EventInterrupted:
		return []Tag{TagInterrupt}
	case combat.EventBroken, combat.EventGuardBroken:
		return []Tag{TagBroken}
	case combat.EventSwitched:
		return []Tag{TagSwitch}
	case combat.EventDefeated:
		return []Tag{TagDefeated}
	case combat.EventRevived:
		return []Tag{TagRevived}
	case combat.EventItemUsed:
		if item := n.content.Items[e.ItemID]; item.Consumable != nil && item.Consumable.Effect == content.EffectRevive {
			return []Tag{TagRevived}
		}
	case combat.EventPhaseChanged:
		return []Tag{TagPhase}
	case combat.EventEnraged:
		return []Tag{TagEnrage}
	case combat.EventFeinted, combat.EventShifted:
		return []Tag{TagTelegraph}
	case combat.EventWeaponBroken:
		return []Tag{TagWeapon}
	case combat.EventStageStarted:
		return []Tag{TagStage}
	case combat.EventBattleEnded:
		if e.Team == n.team {
			return []Tag{TagClear}
		}
		return []Tag{TagWipe}
	}
	return nil
}

func (n *Narrator) statusName(s content.Status) string {
	if s == "" {
		return ""
	}
	return n.label("label_status_" + string(s))
}

func (n *Narrator) name(id string) string {
	if a, ok := n.actors[id]; ok {
		return a.Name
	}
	return id
}

func (n *Narrator) side(id string) Category {
	if n.actors[id].Team == n.team {
		return Ally
	}
	return Enemy
}

// setback 是破綻、破防、倒地的分類：發生在我方時是警告。
func (n *Narrator) setback(id string) Category {
	if n.side(id) == Ally {
		return Warning
	}
	return Enemy
}

// label 回傳填進句子的詞彙；詞彙不輪用。
func (n *Narrator) label(key string) string {
	return n.content.Template(n.style, key, 0)
}

func fill(text string, values map[string]string) string {
	pairs := make([]string, 0, 2*len(values))
	for k, v := range values {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}
