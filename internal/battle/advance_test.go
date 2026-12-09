package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

// advanceRoom 建立一趟一擊過關的爬塔，推進到第一個整備點。
func advanceRoom(t *testing.T, c *content.Content, hero Hero, floor int, opts ...Option) (*Room, chan time.Time, *Subscriber, []Line, Intermission) {
	t.Helper()
	c.Rules.RestMinTicks = 0
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(3, 1)), append(opts, WithFloor(floor))...)
	if err != nil {
		t.Fatal(err)
	}
	r, ticks := run(t, room)
	s := join(t, r, content.StyleMixed)
	first := snapshot(t, s)
	if first.Phase == string(PhaseRest) {
		return r, ticks, s, first.Lines, receive(t, s).Data.(Intermission)
	}
	lines, im := collectRest(t, r, ticks, s)
	return r, ticks, s, append(first.Lines, lines...), im
}

// collectRest 推進到整備點，回傳期間收到的戰報與整備點內容。
func collectRest(t *testing.T, r *Room, ticks chan time.Time, s *Subscriber) ([]Line, Intermission) {
	t.Helper()
	var lines []Line
	for range 20000 {
		for len(s.ch) > 0 {
			switch d := receive(t, s).Data.(type) {
			case Update:
				lines = append(lines, d.Lines...)
			case Intermission:
				return lines, d
			}
		}
		ticks <- time.Time{}
		flush(t, r)
	}
	t.Fatal("沒有進入整備點")
	return nil, Intermission{}
}

func separators(lines []Line) int {
	n := 0
	for _, l := range lines {
		if strings.HasPrefix(l.Text, "── ") {
			n++
		}
	}
	return n
}

// 連續推進逐關結算與擲掉落，停下時整備點彙總期間收穫；下一次單關繼續不再附彙總。
func TestAdvance(t *testing.T) {
	ctx := context.Background()
	c := projectContent(t)
	c.Rules.AdvanceStages, c.Rules.StageEventChance = 3, 0
	rc := &recorder{}
	r, ticks, s, _, before := advanceRoom(t, c, strongHero(c, rc.settle), 1)
	if before.Advance != nil || before.Upcoming == nil || before.Upcoming.Floor != 2 {
		t.Fatalf("第一個整備點 = %+v", before)
	}
	if err := r.Advance(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.Advance(ctx); !errors.Is(err, ErrNotResting) {
		t.Fatalf("推進中再推進 = %v", err)
	}
	lines, im := collectRest(t, r, ticks, s)
	wolf := c.Monsters["gray_wolf"].Rewards
	if im.Cleared != 4 || im.Advance == nil || im.Advance.Stages != 3 || im.Advance.Reason != StopDone {
		t.Fatalf("停下的整備點 = %+v %+v", im, im.Advance)
	}
	if im.Advance.Coins != 3*wolf.Coins || im.Haul.Coins != 4*wolf.Coins || im.Gained.Exp != 3*wolf.Exp {
		t.Fatalf("期間收穫 = %+v、總收穫 %+v、經驗 %+v", im.Advance, im.Haul, im.Gained)
	}
	if got := rc.all(); len(got) != 4 || got[3].Cleared != 4 {
		t.Fatalf("逐關結算 = %+v", got)
	}
	if n := separators(lines); n != 3 {
		t.Fatalf("分隔 %d 行：%+v", n, lines)
	}

	// 重連看得到相同的彙總。
	again := join(t, r, content.StyleMixed)
	snapshot(t, again)
	if got := receive(t, again).Data.(Intermission); got.Advance == nil || got.Advance.Stages != 3 {
		t.Fatalf("重連的整備點 = %+v", got)
	}
	drain(t, s)
	if err := r.Continue(ctx); err != nil {
		t.Fatal(err)
	}
	if _, im := collectRest(t, r, ticks, s); im.Advance != nil || im.Cleared != 5 {
		t.Fatalf("單關繼續 = %+v", im)
	}
}

func TestAdvanceStops(t *testing.T) {
	pit := map[string]content.StageEvent{"pit": {ID: "pit", Name: "陷阱", Kind: content.EventTrap, Line: "踩空了", Weight: 1, HPRatio: 0.7}}
	tests := []struct {
		name           string
		floor          int
		trap           bool
		cleared, count int
		reason         string
	}{
		{"打倒 BOSS", 9, false, 10, 1, StopBoss},
		{"BOSS 關前停下", 1, false, 9, 8, StopBossNext},
		{"本層最後一關", 99, false, 100, 1, StopTop},
		{"HP 過低", 1, true, 2, 1, StopLowHP},
		{"滿指定關數", 11, false, 18, 7, StopDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := projectContent(t)
			c.Rules.AdvanceStages, c.Rules.StageEventChance = 20, 0
			if tt.reason == StopDone {
				c.Rules.AdvanceStages = 7
			}
			if tt.trap {
				c.Rules.StageEventChance, c.Events = 1, pit
			}
			r, ticks, s, _, _ := advanceRoom(t, c, strongHero(c, (&recorder{}).settle), tt.floor)
			if err := r.Advance(context.Background()); err != nil {
				t.Fatal(err)
			}
			_, im := collectRest(t, r, ticks, s)
			if im.Cleared != tt.cleared || im.Advance.Stages != tt.count || im.Advance.Reason != tt.reason {
				t.Fatalf("整備點 = %d %+v", im.Cleared, im.Advance)
			}
			if tt.reason == StopTop {
				if err := r.Advance(context.Background()); !errors.Is(err, ErrTopFloor) {
					t.Fatalf("最後一關再推進 = %v", err)
				}
			}
		})
	}
}

// 自動補給在推進的關卡之間生效，補回門檻以上就不停下。
func TestAdvanceRefills(t *testing.T) {
	c := projectContent(t)
	c.Rules.AdvanceStages, c.Rules.StageEventChance = 3, 1
	c.Events = map[string]content.StageEvent{"pit": {ID: "pit", Name: "陷阱", Kind: content.EventTrap, Line: "踩空了", Weight: 1, HPRatio: 0.7}}
	hero := strongHero(c, (&recorder{}).settle)
	hero.Items, hero.Refill = map[string]int{"healing_potion": 20}, 90
	r, ticks, s, _, _ := advanceRoom(t, c, hero, 1)
	if err := r.Advance(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, im := collectRest(t, r, ticks, s); im.Advance.Reason != StopDone || im.Advance.Stages != 3 {
		t.Fatalf("整備點 = %+v", im.Advance)
	}
}

// 停留時間不足時拒絕。
func TestAdvanceTooSoon(t *testing.T) {
	c := projectContent(t)
	r, _, _, _, _ := advanceRoom(t, c, strongHero(c, nil), 1)
	if err := r.call(context.Background(), func() { r.content.Rules.RestMinTicks = 10 }); err != nil {
		t.Fatal(err)
	}
	if err := r.Advance(context.Background()); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("Advance = %v", err)
	}
}

// 推進中全滅照常結束這趟。
func TestAdvanceWipe(t *testing.T) {
	c := projectContent(t)
	c.Rules.AdvanceMinHP, c.Rules.StageEventChance = 0, 1
	c.Events = map[string]content.StageEvent{"pit": {ID: "pit", Name: "陷阱", Kind: content.EventTrap, Line: "踩空了", Weight: 1, HPRatio: 1}}
	rc := &recorder{}
	r, ticks, s, _, _ := advanceRoom(t, c, strongHero(c, rc.settle), 1)
	// 之後的狼打不死又打得痛，只剩 1 HP 的角色撐不住。
	if err := r.call(context.Background(), func() {
		wolf := c.Monsters["gray_wolf"]
		wolf.Stats.HP, wolf.Stats.Attack = 10_000_000, 10_000
		c.Monsters["gray_wolf"] = wolf
		for _, m := range wolf.Moves {
			skill := c.Skills[m.SkillID]
			skill.Interruptible = false
			c.Skills[m.SkillID] = skill
		}
		r.base[0].Attack, r.base[0].Strength = 0, 0
		r.base[0].Auto.ParryChance, r.base[0].Auto.DodgeChance = 0, 0
	}); err != nil {
		t.Fatal(err)
	}
	if err := r.Advance(context.Background()); err != nil {
		t.Fatal(err)
	}
	updates := finish(t, r, ticks, s)
	if last := updates[len(updates)-1]; !last.Ended || last.Victory {
		t.Fatalf("結束 = %+v", last)
	}
	if got := rc.all(); !got[len(got)-1].Wiped {
		t.Fatalf("結算 = %+v", got)
	}
}

// 立即結算下一次打完全部關卡；重播的戰報與當時相同（各關的敵人名稱不混用）。
func TestAdvanceInstantReplay(t *testing.T) {
	c := towerContent(t)
	c.Rules.AdvanceStages, c.Rules.StageEventChance = 4, 0
	hero := strongHero(c, (&recorder{}).settle)
	hero.Attack = 100000
	r, _, s, lines, _ := advanceRoom(t, c, hero, 1, WithInstant())
	if err := r.Advance(context.Background()); err != nil {
		t.Fatal(err)
	}
	var im Intermission
	for im.Advance == nil {
		switch d := receive(t, s).Data.(type) {
		case Update:
			lines = append(lines, d.Lines...)
		case Intermission:
			im = d
		}
	}
	if im.Cleared != 5 || im.Advance.Stages != 4 {
		t.Fatalf("整備點 = %d %+v", im.Cleared, im.Advance)
	}
	replay := snapshot(t, join(t, r, content.StyleMixed)).Lines
	if !reflect.DeepEqual(replay, lines) {
		t.Fatalf("重播不同：\n%+v\n%+v", replay, lines)
	}
	var all strings.Builder
	for _, l := range replay {
		all.WriteString(l.Text)
	}
	for _, name := range []string{"灰脊狼", "噬人花苞", "狂鬃山豬"} {
		if !strings.Contains(all.String(), name) {
			t.Errorf("戰報沒有 %s", name)
		}
	}
}

// 有關卡超過立即結算上限時，該關依 tick 打完後停在整備點。
func TestAdvanceTimeout(t *testing.T) {
	c := projectContent(t)
	c.Rules.StageEventChance = 0
	r, ticks, s, _, _ := advanceRoom(t, c, strongHero(c, nil), 1, WithInstant())
	if err := r.call(context.Background(), func() { r.limit = 1 }); err != nil {
		t.Fatal(err)
	}
	if err := r.Advance(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, im := collectRest(t, r, ticks, s); im.Cleared != 2 || im.Advance.Stages != 1 || im.Advance.Reason != StopTimeout {
		t.Fatalf("整備點 = %d %+v", im.Cleared, im.Advance)
	}
}

// 首次開放新的層時，整備點附上該層第 1 關；已開放的角色不再提示。
func TestOpenedLayer(t *testing.T) {
	for layers, want := range map[int]int{1: 101, 2: 0} {
		c := projectContent(t)
		hero := strongHero(c, nil)
		hero.Layers = layers
		_, _, _, _, im := advanceRoom(t, c, hero, 50)
		got := 0
		if im.Opened != nil {
			got = im.Opened.Floor
		}
		if got != want {
			t.Errorf("開放 %d 層的角色：Opened = %d，want %d", layers, got, want)
		}
	}
}

func TestPreviewStage(t *testing.T) {
	c := towerContent(t)
	p, ok := PreviewStage(c, 4)
	if !ok || p.Boss || len(p.Monsters) != 2 || p.Monsters[0].Name != "灰脊狼" || len(p.Monsters[1].Weaknesses) == 0 || len(p.Monsters[0].Drops) == 0 {
		t.Fatalf("第 4 關 = %+v", p)
	}
	if boss, _ := PreviewStage(c, 10); !boss.Boss {
		t.Fatalf("第 10 關 = %+v", boss)
	}
	if hounds, _ := PreviewStage(c, 103); len(hounds.Monsters) != 1 || hounds.Monsters[0].Count != 2 {
		t.Fatalf("第 103 關 = %+v", hounds)
	}
	if _, ok := PreviewStage(c, c.Rules.Tower.Total()+1); ok {
		t.Fatal("超出塔的範圍")
	}
}
