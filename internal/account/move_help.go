package account

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/narrate"
)

// moveBody 是一個招式的說明卡（CHR-09、UI-15），文字與數值都由 content/ 產生。
type moveBody struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Lines       []string `json:"lines"`
}

var attackTypeNames = map[content.AttackType]string{
	content.Slash: "斬", content.Pierce: "突", content.Blunt: "打",
}

// skillHelp 是角色劍技的說明。
func skillHelp(c *content.Content, s content.Skill) moveBody {
	lines := []string{shapeLine(s)}
	lines = append(lines, powerLines(s)...)
	lines = append(lines, fmt.Sprintf("SP %d・%s", s.SPCost, cooldownText(s.Cooldown)), timingLine(s))
	lines = append(lines, inflictLine(s), fmt.Sprintf("部位傷害 ×%s", numberText(partMultiplier(s))))
	interrupt := "出招中不會被打斷"
	if s.Interruptible {
		interrupt = "出招中可被打斷"
	}
	combo := "連擊：不能從其他招式接出"
	if len(s.ComboFrom) > 0 {
		names := make([]string, len(s.ComboFrom))
		for i, id := range s.ComboFrom {
			names[i] = c.Skills[id].Name
		}
		combo = "連擊：可從" + strings.Join(names, "、") + "接出"
	}
	return moveBody{ID: s.ID, Name: s.Name, Description: s.Motion, Lines: append(lines, interrupt, combo)}
}

// basicHelp 是武器普通攻擊的說明：單段、單體，不耗 SP、沒有冷卻。
func basicHelp(c *content.Content, w content.Weapon) moveBody {
	b := w.BasicAttack
	body := skillHelp(c, content.Skill{
		Name: "普通攻擊", AttackType: b.AttackType, Windup: b.Windup, Hits: 1,
		Multiplier: b.Multiplier, Recovery: b.Recovery, Interruptible: b.Interruptible,
		Target: content.Single, Motion: b.Motion,
	})
	body.ID = narrate.BasicMoveID(w.ID)
	body.Name = fmt.Sprintf("普通攻擊（%s）", w.Name)
	return body
}

// monsterMoveHelp 是怪物招式的說明：不列 SP，另列能否招架、格擋與打斷。
func monsterMoveHelp(s content.Skill) moveBody {
	lines := []string{shapeLine(s)}
	if s.Summon == nil {
		lines = append(lines, powerLines(s)...)
	} else {
		lines = append(lines, "召喚小怪，不造成傷害")
	}
	lines = append(lines, cooldownText(s.Cooldown), timingLine(s))
	if s.Summon == nil {
		lines = append(lines, inflictLine(s))
	}
	can := func(ok bool, what string) string {
		if ok {
			return "可" + what
		}
		return "不可" + what
	}
	lines = append(lines, strings.Join([]string{can(s.Parryable, "招架"), can(s.Blockable, "格擋"), can(s.Interruptible, "打斷")}, "・"))
	return moveBody{ID: s.ID, Name: s.Name, Description: s.Motion, Lines: lines}
}

// moveCatalog 列出戰報裡可能出現的所有招式：劍技、各武器的普通攻擊與怪物招式。
func moveCatalog(c *content.Content) []moveBody {
	var out []moveBody
	owned := map[string]bool{}
	for _, id := range slices.Sorted(maps.Keys(c.Weapons)) {
		w := c.Weapons[id]
		out = append(out, basicHelp(c, w))
		for _, skillID := range w.SkillIDs {
			owned[skillID] = true
			out = append(out, skillHelp(c, c.Skills[skillID]))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.Skills)) {
		if !owned[id] {
			out = append(out, monsterMoveHelp(c.Skills[id]))
		}
	}
	return out
}

func shapeLine(s content.Skill) string {
	target := "單體"
	if s.Target == content.Area {
		target = "範圍"
	}
	return fmt.Sprintf("屬性 %s・%s", attackTypeNames[s.AttackType], target)
}

// powerLines 是倍率與每秒倍率。每秒倍率只用招式基礎值：總倍率 ÷ 從出招到硬直結束的秒數。
func powerLines(s content.Skill) []string {
	total := s.Multiplier * float64(s.Hits)
	ticks := s.Windup + (s.Hits-1)*s.HitInterval + s.Recovery
	lines := []string{
		fmt.Sprintf("倍率 %s × %d 段（總倍率 %s）", numberText(s.Multiplier), s.Hits, numberText(total)),
		fmt.Sprintf("每秒倍率 %.2f", total/(float64(ticks)/10)),
	}
	if s.Hits > 1 {
		lines = append(lines, "多段招式每段都會扣一次目標防禦力")
	}
	return lines
}

func timingLine(s content.Skill) string {
	line := fmt.Sprintf("出招 %s 秒・硬直 %s 秒", secondsText(float64(s.Windup)), secondsText(float64(s.Recovery)))
	if s.Hits > 1 {
		line += fmt.Sprintf("・段數間隔 %s 秒", secondsText(float64(s.HitInterval)))
	}
	return line
}

func cooldownText(ticks int) string {
	if ticks == 0 {
		return "無冷卻"
	}
	return fmt.Sprintf("冷卻 %s 秒", secondsText(float64(ticks)))
}

func inflictLine(s content.Skill) string {
	if s.Inflict == nil {
		return "附加狀態：無"
	}
	return fmt.Sprintf("附加狀態：%s（%s%%）", s.Inflict.Status.Name(), percentText(s.Inflict.Chance))
}

func partMultiplier(s content.Skill) float64 {
	if s.PartMultiplier == 0 {
		return 1
	}
	return s.PartMultiplier
}

// defenseHelp 說明防禦力與三種防禦動作的差別（UI-16）；機率是目前武器的基礎值。
func defenseHelp(r content.CombatRules, w content.Weapon) []string {
	chance := func(v float64) string {
		if v == 0 {
			return "這把武器不使用"
		}
		return fmt.Sprintf("%s基礎機率 %s%%", w.Name, percentText(v))
	}
	return []string{
		"防禦力：被打中時直接從傷害中扣掉（最低 1），不消耗 SP；SP 不足時照樣有效。",
		fmt.Sprintf("招架：消耗 SP %d，成功時不受傷害，並讓攻擊者出現 %s 秒破綻（力量可延長）。%s。",
			r.Parry.SPCost, secondsText(float64(r.BreakDuration)), chance(w.DefenseChance.Parry)),
		fmt.Sprintf("迴避：消耗 SP %d，成功時不受傷害。%s。", r.Dodge.SPCost, chance(w.DefenseChance.Dodge)),
		fmt.Sprintf("格擋：舉起架勢期間每秒消耗 SP %d，每擋下一段再消耗 %d，承受傷害變為 %s%%；SP 耗盡會破防。%s。",
			r.Block.SPDrain, r.Block.SPPerHit, percentText(r.Block.DamageMultiplier), chance(w.DefenseChance.Block)),
	}
}
