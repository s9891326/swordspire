package content

import (
	"time"
	_ "time/tzdata" // 部署環境沒有時區資料庫時仍能讀取活動時區
)

// EventFloor 是限時活動挑戰在「起始關」位置上的代號：它不在塔裡，沒有下一關。
const EventFloor = -1

// EventBoss 是每年固定期間開放的限時活動魔王（MON-07）。
type EventBoss struct {
	MonsterID string
	// Start 與 End 是每年開放的第一天與最後一天（含），以 月×100+日 表示。
	Start, End int
	Location   *time.Location // 日期依這個時區判斷
	// FirstKill 是每個角色每天第一次擊倒另外取得的道具；經驗與晶幣是怪物的 rewards。
	FirstKill []ItemStack
}

// Open 回報 now 是否在活動期間內。
func (e *EventBoss) Open(now time.Time) bool {
	if e == nil {
		return false
	}
	_, month, day := now.In(e.Location).Date()
	d := int(month)*100 + day
	return d >= e.Start && d <= e.End
}

// Day 回傳 now 在活動時區的日期，用來判斷每天第一次擊倒。
func (e *EventBoss) Day(now time.Time) string { return now.In(e.Location).Format(time.DateOnly) }

// parseEventBoss 讀取限時活動魔王；欄位可以省略。
func parseEventBoss(parent *object, key string, c *Content) *EventBoss {
	o := parent.optionalObject(key)
	if o == nil {
		return nil
	}
	defer o.done()
	e := &EventBoss{MonsterID: o.str("monster"), Start: parseMonthDay(o, "start"), End: parseMonthDay(o, "end"), Location: time.UTC}
	if _, ok := c.Monsters[e.MonsterID]; e.MonsterID != "" && !ok {
		o.failField("monster", "找不到怪物 %q", e.MonsterID)
	}
	// 值為 0 表示該欄讀取失敗，已回報過。
	if e.Start > 0 && e.End > 0 && e.End < e.Start {
		o.failField("end", "不可早於 start（活動期間不跨年）")
	}
	if name := o.str("timezone"); name != "" {
		loc, err := time.LoadLocation(name)
		if err != nil {
			o.failField("timezone", "未知的時區 %q", name)
		} else {
			e.Location = loc
		}
	}
	e.FirstKill = parseStacks(o, "first_kill", c)
	return e
}

// parseMonthDay 讀取「MM-DD」格式的日期，回傳 月×100+日；格式有誤時為 0。
func parseMonthDay(o *object, key string) int {
	s := o.str(key)
	if s == "" {
		return 0
	}
	t, err := time.Parse("01-02", s)
	if err != nil {
		o.failField(key, "日期 %q 需為 MM-DD", s)
		return 0
	}
	return int(t.Month())*100 + t.Day()
}
