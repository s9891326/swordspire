package content

import "slices"

// QuestCategory 是任務分類。
type QuestCategory string

// 任務分類。
const (
	QuestGuide  QuestCategory = "guide"  // 新手引導
	QuestHunt   QuestCategory = "hunt"   // 討伐
	QuestGather QuestCategory = "gather" // 蒐集
	QuestCraft  QuestCategory = "craft"  // 製作
)

// GoalType 是任務目標的種類。
type GoalType string

// 任務目標的種類。
const (
	GoalKill     GoalType = "kill"     // 擊倒怪物
	GoalFloor    GoalType = "floor"    // 通過樓層
	GoalAllocate GoalType = "allocate" // 分配屬性點
	GoalCraft    GoalType = "craft"    // 製作
	GoalDeliver  GoalType = "deliver"  // 繳交素材
)

// Goal 是任務目標。
type Goal struct {
	Type GoalType
	// Target 是怪物（kill）、配方（craft）或素材（deliver）的 ID；kill 與 craft 空字串代表不限。
	Target string
	Count  int // floor 時是要通過的層數
}

// QuestReward 是完成任務的獎勵。
type QuestReward struct {
	Exp   int
	Coins int
	Items []ItemStack
}

// Quest 是一個任務（WLD-05）。每個角色只能完成一次。
type Quest struct {
	ID          string
	Name        string
	Category    QuestCategory
	Description string
	Requires    []string // 需先領過獎的任務
	Goal        Goal
	Reward      QuestReward
}

// Quest 依 ID 找任務。
func (c *Content) Quest(id string) (Quest, bool) {
	i := slices.IndexFunc(c.Quests, func(q Quest) bool { return q.ID == id })
	if i < 0 {
		return Quest{}, false
	}
	return c.Quests[i], true
}

// parseQuest 需在怪物、道具與配方之後呼叫；requires 只能指向已讀過的任務，因此不會循環。
func parseQuest(o *object, id string, c *Content) Quest {
	q := Quest{ID: id, Name: o.str("name"), Category: QuestCategory(o.str("category")), Description: o.str("description")}
	if q.Category != "" && !slices.Contains([]QuestCategory{QuestGuide, QuestHunt, QuestGather, QuestCraft}, q.Category) {
		o.failField("category", "未知的任務分類 %q", q.Category)
	}
	for _, e := range o.optionalList("requires") {
		need := e.str()
		if _, ok := c.Quest(need); need != "" && !ok {
			e.fail("找不到前面的任務 %q", need)
		}
		q.Requires = append(q.Requires, need)
	}
	if g := o.object("goal"); g != nil {
		q.Goal = parseGoal(g, c)
		g.done()
	}
	if r := o.object("reward"); r != nil {
		q.Reward = QuestReward{Exp: r.optionalInteger("exp", 0), Coins: r.optionalInteger("coins", 0)}
		for _, e := range r.optionalList("items") {
			s := e.object()
			if s == nil {
				continue
			}
			stack := ItemStack{ItemID: s.str("item"), Quantity: s.integer("quantity", 1)}
			if _, ok := c.Items[stack.ItemID]; stack.ItemID != "" && !ok {
				s.failField("item", "找不到道具 %q", stack.ItemID)
			}
			q.Reward.Items = append(q.Reward.Items, stack)
			s.done()
		}
		r.done()
	}
	return q
}

func parseGoal(o *object, c *Content) Goal {
	g := Goal{Type: GoalType(o.str("type")), Count: o.integer("count", 1)}
	if _, ok := o.fields["target"]; ok {
		g.Target = o.str("target")
	}
	known := true
	switch g.Type {
	case GoalKill:
		_, known = c.Monsters[g.Target]
	case GoalCraft:
		_, known = c.Recipes[g.Target]
	case GoalDeliver:
		known = c.Items[g.Target].Kind == KindMaterial
		if g.Target == "" {
			o.failField("target", "繳交任務需要指定素材")
		}
	case GoalFloor, GoalAllocate:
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
