package content

// StageEventKind 是關卡間事件的種類。
type StageEventKind string

// 關卡間事件的種類。
const (
	EventChest  StageEventKind = "chest"  // 寶箱：晶幣與掉落進入本趟收穫
	EventSpring StageEventKind = "spring" // 泉水：回復 HP / SP
	EventTrap   StageEventKind = "trap"   // 陷阱：失去 HP
)

// StageEvent 是過關後可能遇到的事件（WLD-04）。
type StageEvent struct {
	ID     string
	Name   string
	Kind   StageEventKind
	Weight int    // 抽選權重
	Line   string // 戰報與整備點顯示的敘述
	// CoinsMin 到 CoinsMax 是寶箱每層的晶幣；只用於寶箱。
	CoinsMin int
	CoinsMax int
	Drops    []Drop // 只用於寶箱
	// HPRatio 與 SPRatio 是佔上限的比例：泉水回復，陷阱只用 HPRatio 扣除。
	HPRatio float64
	SPRatio float64
}

func parseStageEvent(o *object, id string, c *Content) StageEvent {
	e := StageEvent{ID: id, Name: o.str("name"), Kind: StageEventKind(o.str("kind")), Weight: o.integer("weight", 1), Line: o.str("line")}
	switch e.Kind {
	case EventChest:
		if coins := o.object("coins"); coins != nil {
			e.CoinsMin, e.CoinsMax = coins.integer("min", 0), coins.integer("max", 0)
			if e.CoinsMin > e.CoinsMax {
				coins.failField("min", "下限 %d 不可高於上限 %d", e.CoinsMin, e.CoinsMax)
			}
			coins.done()
		}
		e.Drops = parseDrops(o.list("drops"), c)
	case EventSpring:
		e.HPRatio, e.SPRatio = o.chance("hp_ratio"), o.chance("sp_ratio")
	case EventTrap:
		e.HPRatio = o.chance("hp_ratio")
	case "":
	default:
		o.failField("kind", "未知的事件種類 %q（只接受 chest、spring、trap）", e.Kind)
	}
	return e
}
