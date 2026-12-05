package combat

import (
	"errors"
	"fmt"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

// Move 是怪物 AI 可選的一招。
type Move struct {
	SkillID string // 必須是同一參戰者的劍技
	Weight  int    // 選中權重，至少 1
}

// MonsterFromContent 將資料檔的怪物轉成參戰者。skills 需包含怪物用到的所有招式。
// 怪物只使用招式，沒有普通攻擊、SP 與防禦動作。
func MonsterFromContent(m content.Monster, skills map[string]content.Skill, id, team string) (Fighter, error) {
	f := Fighter{
		ID: id, Team: team,
		MaxHP: m.Stats.HP, Attack: m.Stats.Attack, Defense: m.Stats.Defense,
		Weaknesses: m.Weaknesses, Immune: m.Immune,
		FleeAfter: Tick(m.FleeAfter),
	}
	// 所有階段用到的招式都要進劍技清單；同一招式在各階段共用一份預兆。
	groups := [][]content.Move{m.Moves}
	for _, p := range m.Phases {
		groups = append(groups, p.Moves)
	}
	for _, group := range groups {
		for _, move := range group {
			if slices.ContainsFunc(f.Skills, func(s Skill) bool { return s.ID == move.SkillID }) {
				continue
			}
			def, ok := skills[move.SkillID]
			if !ok {
				return Fighter{}, fmt.Errorf("怪物 %q：找不到招式 %q", m.ID, move.SkillID)
			}
			skill := SkillFromContent(def)
			skill.Telegraph = move.Telegraph
			f.Skills = append(f.Skills, skill)
		}
	}
	for _, move := range m.Moves {
		f.Moves = append(f.Moves, Move{SkillID: move.SkillID, Weight: move.Weight})
	}
	bossFromContent(&f, m)
	for _, p := range m.Parts {
		f.Parts = append(f.Parts, partFromContent(p))
	}
	f.LastHit = m.LastHitDrop != nil
	return f, nil
}

// validateMoves 檢查招式清單；skills 是參戰者擁有的劍技 ID。
func validateMoves(moves []Move, skills map[string]bool) error {
	seen := map[string]bool{}
	for _, m := range moves {
		switch {
		case !skills[m.SkillID]:
			return fmt.Errorf("AI 招式 %q 不在劍技清單中", m.SkillID)
		case seen[m.SkillID]:
			return fmt.Errorf("AI 招式 %q 重複", m.SkillID)
		case m.Weight < 1:
			return errors.New("AI 招式權重必須至少為 1")
		}
		seen[m.SkillID] = true
	}
	return nil
}

// Threat 回傳 enemyID 在 fighterID 身上累積的仇恨；找不到時為 0。
func (b *Battle) Threat(fighterID, enemyID string) int {
	f, ok := b.byID[fighterID]
	if !ok {
		return 0
	}
	return f.threat[enemyID]
}

// addThreat 累積仇恨。只有怪物 AI 會讀取，其他參戰者不記錄。
func (f *fighter) addThreat(enemyID string, amount int) {
	if len(f.Moves) > 0 {
		f.threat[enemyID] += amount
	}
}

// decide 讓由 AI 控制且可行動的 f 選招與目標。沒有可施放的招式或沒有敵人時不下指令。
// 有指令時先取一個亂數選招；單體攻擊依序可能再取亂數決定是否打自動防禦者（見 aim）、
// 在仇恨同為最高者中選目標。
func (b *Battle) decide(f *fighter) (Command, bool) {
	if len(f.Moves) == 0 || f.Phase != PhaseReady {
		return Command{}, false
	}
	enemies := b.opponents(f)
	if len(enemies) == 0 {
		return Command{}, false
	}

	var usable []Skill
	var scores []float64
	total := 0.0
	for _, m := range f.Moves {
		s, ok := f.skill(m.SkillID)
		if !ok || f.sealed(s.ID) || b.tick < f.readyAt[s.ID] || f.SP < s.SPCost {

			continue
		}
		score := float64(m.Weight) * b.staleness(f, s.ID)
		usable = append(usable, s)
		scores = append(scores, score)
		total += score
	}
	if len(usable) == 0 {
		return Command{}, false
	}

	roll := b.rng.Float64() * total
	chosen := 0
	for chosen < len(usable)-1 && roll >= scores[chosen] {
		roll -= scores[chosen]
		chosen++
	}

	c := Command{ActorID: f.ID, Kind: CommandSkill, SkillID: usable[chosen].ID}
	if !usable[chosen].Attack.Area {
		c.TargetID = b.aim(f, enemies).ID
	}
	return c, true
}

// staleness 回傳招式因閒置而得到的權重倍率：剛用過接近 1，閒置滿 AIStaleTicks 或從未用過為 2。
func (b *Battle) staleness(f *fighter, skillID string) float64 {
	limit := b.rules.AIStaleTicks
	if limit == 0 {
		return 1
	}
	idle := limit
	if used, ok := f.usedAt[skillID]; ok {
		idle = min(limit, b.tick-used)
	}
	return 1 + float64(idle)/float64(limit)
}

// hated 回傳 enemies 中仇恨最高者，同分時隨機。enemies 不可為空。
func (b *Battle) hated(f *fighter, enemies []*fighter) *fighter {
	var top []*fighter
	for _, e := range enemies {
		switch {
		case len(top) == 0 || f.threat[e.ID] > f.threat[top[0].ID]:
			top = []*fighter{e}
		case f.threat[e.ID] == f.threat[top[0].ID]:
			top = append(top, e)
		}
	}
	if len(top) == 1 {
		return top[0]
	}
	return top[min(len(top)-1, int(b.rng.Float64()*float64(len(top))))]
}
