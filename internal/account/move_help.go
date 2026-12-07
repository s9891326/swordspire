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

// skillHelp 是角色劍技的說明。每行是「標籤：內容」，前端依第一個「：」拆成兩欄。
func skillHelp(c *content.Content, s content.Skill) moveBody {
	lines := []string{shapeLine(s), powerLine(s), fmt.Sprintf("消耗：SP %d・%s", s.SPCost, cooldownText(s.Cooldown)), timingLine(s), inflictLine(s)}
	if m := partMultiplier(s); m != 1 {
		lines = append(lines, fmt.Sprintf("部位傷害：×%s", numberText(m)))
	}
	lines = append(lines, interruptLine(s))
	combo := "連擊：無法從其他招式接出"
	if len(s.ComboFrom) > 0 {
		names := make([]string, len(s.ComboFrom))
		for i, id := range s.ComboFrom {
			names[i] = c.Skills[id].Name
		}
		combo = "連擊：可從" + strings.Join(names, "、") + "接出"
	}
	lines = append(lines, combo)
	if s.Hits > 1 {
		lines = append(lines, "註：每段都會扣一次目標防禦力")
	}
	return moveBody{ID: s.ID, Name: s.Name, Description: s.Motion, Lines: lines}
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

// monsterMoveHelp 是怪物招式的說明：不列 SP 與連擊。
func monsterMoveHelp(s content.Skill) moveBody {
	lines := []string{shapeLine(s)}
	if s.Summon == nil {
		lines = append(lines, powerLine(s))
	} else {
		lines = append(lines, "效果：召喚小怪，不造成傷害")
	}
	lines = append(lines, "消耗："+cooldownText(s.Cooldown), timingLine(s))
	if s.Summon == nil {
		lines = append(lines, inflictLine(s))
		if s.Hits > 1 {
			lines = append(lines, "註：每段都會扣一次目標防禦力")
		}
	}
	lines = append(lines, interruptLine(s))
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
	return fmt.Sprintf("類型：%s・%s", attackTypeNames[s.AttackType], target)
}

// powerLine 是倍率與每秒倍率。每秒倍率只用招式基礎值：總倍率 ÷ 從出招到硬直結束的秒數。
func powerLine(s content.Skill) string {
	total := s.Multiplier * float64(s.Hits)
	ticks := s.Windup + (s.Hits-1)*s.HitInterval + s.Recovery
	perSecond := total / (float64(ticks) / 10)
	if s.Hits == 1 {
		return fmt.Sprintf("威力：×%s（每秒 %.2f）", numberText(total), perSecond)
	}
	return fmt.Sprintf("威力：×%s，共 %d 段，合計 ×%s（每秒 %.2f）", numberText(s.Multiplier), s.Hits, numberText(total), perSecond)
}

func timingLine(s content.Skill) string {
	line := fmt.Sprintf("時間：出招 %s 秒・硬直 %s 秒", secondsText(float64(s.Windup)), secondsText(float64(s.Recovery)))
	if s.Hits > 1 {
		line += fmt.Sprintf("・每段間隔 %s 秒", secondsText(float64(s.HitInterval)))
	}
	return line
}

func cooldownText(ticks int) string {
	if ticks == 0 {
		return "無冷卻"
	}
	return fmt.Sprintf("冷卻 %s 秒", secondsText(float64(ticks)))
}

func interruptLine(s content.Skill) string {
	if s.Interruptible {
		return "打斷：出招中可被打斷"
	}
	return "打斷：出招中不會被打斷"
}

func inflictLine(s content.Skill) string {
	if s.Inflict == nil {
		return "附加：無"
	}
	return fmt.Sprintf("附加：%s（%s%%）", s.Inflict.Status.Name(), percentText(s.Inflict.Chance))
}

func partMultiplier(s content.Skill) float64 {
	if s.PartMultiplier == 0 {
		return 1
	}
	return s.PartMultiplier
}
