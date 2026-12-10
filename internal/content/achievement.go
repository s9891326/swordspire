package content

import "slices"

// 只有成就使用的目標種類；成就也能用任務的 kill、craft、floor。
const (
	GoalLevel    GoalType = "level"    // 角色等級
	GoalClears   GoalType = "clears"   // 累計過關數
	GoalParries  GoalType = "parries"  // 招架成功次數
	GoalSwitches GoalType = "switches" // 切換接手次數
)

// Achievement 是一項成就（WLD-08）：達成後可以掛上它的稱號。
// 目標只能用不會倒退的累計值，解鎖狀態由角色紀錄推算，不另外保存。
type Achievement struct {
	ID          string
	Name        string
	Description string
	Title       string
	Goal        Goal
}

// Achievement 依 ID 找成就。
func (c *Content) Achievement(id string) (Achievement, bool) {
	i := slices.IndexFunc(c.Achievements, func(a Achievement) bool { return a.ID == id })
	if i < 0 {
		return Achievement{}, false
	}
	return c.Achievements[i], true
}

// Title 回傳成就 id 的稱號；空字串或已移除的成就回傳空字串。
func (c *Content) Title(id string) string {
	a, _ := c.Achievement(id)
	return a.Title
}

// parseAchievement 需在怪物與配方之後呼叫。
func parseAchievement(o *object, id string, c *Content) Achievement {
	a := Achievement{ID: id, Name: o.str("name"), Description: o.str("description"), Title: o.str("title")}
	if g := o.object("goal"); g != nil {
		a.Goal = parseAchievementGoal(g, c)
		g.done()
	}
	return a
}

func parseAchievementGoal(o *object, c *Content) Goal {
	g := Goal{Type: GoalType(o.str("type")), Count: o.integer("count", 1)}
	if o.has("target") {
		g.Target = o.str("target")
	}
	known := true
	switch g.Type {
	case GoalKill:
		_, known = c.Monsters[g.Target]
	case GoalCraft:
		_, known = c.Recipes[g.Target]
	case GoalFloor, GoalLevel, GoalClears, GoalParries, GoalSwitches:
		if g.Target != "" {
			o.failField("target", "這種目標沒有 target")
		}
	case "":
	default:
		o.failField("type", "未知的目標種類 %q", g.Type)
	}
	if g.Target != "" && !known {
		o.failField("target", "找不到目標 %q", g.Target)
	}
	return g
}
