package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

const waitLimit = 5 * time.Second

// projectContent 載入專案內容，並把每一關的敵人都換成沒有成長倍率的灰脊狼，讓測試不受各關
// 怪物影響；實際內容用 towerContent 測試。
func projectContent(t *testing.T) *content.Content {
	t.Helper()
	c := flatContent(t)
	wolf := [][]string{{"gray_wolf"}}
	for i := range c.Rules.Tower.Layers {
		c.Rules.Tower.Layers[i].Monsters, c.Rules.Tower.Layers[i].Bosses = wolf, wolf
	}
	return c
}

// flatContent 載入專案內容並拿掉層與關的成長倍率與稀有怪，怪物維持資料檔的原始數值。
func flatContent(t *testing.T) *content.Content {
	t.Helper()
	c := towerContent(t)
	c.Rules.Tower.StatsPerStage, c.Rules.Tower.RewardPerStage = 0, 0
	c.Rules.Tower.Rare = nil
	for i := range c.Rules.Tower.Layers {
		l := &c.Rules.Tower.Layers[i]
		l.Multiplier, l.StatMultiplier, l.StatsPerStage = 1, 1, 0
	}
	for id, m := range c.Monsters {
		m.Solo = nil
		c.Monsters[id] = m
	}
	return c
}

// towerContent 載入專案內容，各層敵人維持 content/ 的設定。
func towerContent(t *testing.T) *content.Content {
	t.Helper()
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// start 建立房間並啟動，回傳推進 tick 用的 channel。
func start(t *testing.T, c *content.Content, weapon string, seed uint64) (*Room, chan time.Time) {
	t.Helper()
	r, err := New(c, []Hero{testHero(c, weapon)}, rand.New(rand.NewPCG(seed, 1)))
	if err != nil {
		t.Fatal(err)
	}
	return run(t, r)
}

// testHero 是學會全部劍技的 1 級角色。
func testHero(c *content.Content, weapon string) Hero {
	base := c.Character.Base
	return Hero{
		Name: "測試者", WeaponID: weapon, SkillIDs: c.Weapons[weapon].SkillIDs,
		HP: base.HP, SP: base.SP, Attack: 8, Defense: 4,
		Strength: base.Strength, Agility: base.Agility,
	}
}

// run 啟動房間，回傳推進 tick 用的 channel。
func run(t *testing.T, r *Room) (*Room, chan time.Time) {
	t.Helper()
	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	go r.Run(ctx, ticks)
	t.Cleanup(func() {
		cancel()
		<-r.done
	})
	return r, ticks
}

func join(t *testing.T, r *Room, style string) *Subscriber {
	t.Helper()
	s, err := r.Join(context.Background(), PlayerID(0), style)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func receive(t *testing.T, s *Subscriber) Message {
	t.Helper()
	select {
	case m, ok := <-s.Messages():
		if !ok {
			t.Fatal("訂閱已關閉")
		}
		return m
	case <-time.After(waitLimit):
		t.Fatal("沒有收到訊息")
	}
	return Message{}
}

func snapshot(t *testing.T, s *Subscriber) Snapshot {
	t.Helper()
	m := receive(t, s)
	data, ok := m.Data.(Snapshot)
	if m.Type != TypeSnapshot || !ok {
		t.Fatalf("訊息 = %+v，want snapshot", m)
	}
	return data
}

// flush 等房間處理完先前送出的 tick 與指令。
func flush(t *testing.T, r *Room) {
	t.Helper()
	if err := r.do(context.Background(), func() {}); err != nil {
		t.Fatal(err)
	}
}

// finish 推進到分出勝負，回傳收到的每批更新。
func finish(t *testing.T, r *Room, ticks chan time.Time, s *Subscriber) []Update {
	t.Helper()
	var updates []Update
	for range 6000 {
		ticks <- time.Time{}
		flush(t, r)
		for len(s.ch) > 0 {
			m := receive(t, s)
			if m.Type == TypeIntermission {
				continue
			}
			u, ok := m.Data.(Update)
			if m.Type != TypeEvents || !ok {
				t.Fatalf("訊息 = %+v，want events", m)
			}
			updates = append(updates, u)
			returnWhenResting(t, r, u)
		}
		select {
		case <-r.Over():
			return updates
		default:
		}
	}
	t.Fatal("6000 tick 內沒有分出勝負")
	return nil
}

func TestBattleRunsToEnd(t *testing.T) {
	c := projectContent(t)
	for weapon := range c.Weapons {
		t.Run(weapon, func(t *testing.T) {
			r, ticks := start(t, c, weapon, 1)
			s := join(t, r, content.StyleMixed)
			first := snapshot(t, s)
			if first.Tick != 0 || first.Ended || first.Floor != 1 || len(first.Fighters) != 2 || len(first.Styles) < 2 || len(first.Lines) != 0 {
				t.Fatalf("初始狀態 = %+v", first)
			}
			hero := first.Fighters[0]
			if hero.Name != "測試者" || hero.HP != hero.MaxHP || hero.Mode != "attack" || first.Fighters[1].Mode != "" {
				t.Errorf("參戰者 = %+v", first.Fighters)
			}

			updates := finish(t, r, ticks, s)
			var lines []Line
			telegraphed := false
			lastTick := 0
			for _, u := range updates {
				if u.Tick < lastTick {
					t.Fatalf("tick 沒有遞增：%d 之後是 %d", lastTick, u.Tick)
				}
				lastTick = u.Tick
				lines = append(lines, u.Lines...)
				for _, f := range u.Fighters {
					if f.Act == nil {
						continue
					}
					if f.Phase != "windup" && f.Phase != "active" || f.Act.Name == "" || f.Act.ImpactTick <= u.Tick {
						t.Fatalf("tick %d 的進行中招式錯誤：%+v %+v", u.Tick, f, *f.Act)
					}
					telegraphed = telegraphed || f.Act.Telegraph != ""
				}
			}
			end := updates[len(updates)-1]
			if !end.Ended || !end.Victory || end.Fighters[1].HP != 0 {
				t.Errorf("結束狀態 = %+v", end)
			}
			if !telegraphed {
				t.Error("沒有看到怪物預兆")
			}

			// 分出勝負後不再推進；重新取得的完整戰報與逐批收到的一致。
			ticks <- time.Time{}
			if err := r.SetStyle(context.Background(), s, content.StyleMixed); err != nil {
				t.Fatal(err)
			}
			full := snapshot(t, s)
			if full.Tick != end.Tick || !reflect.DeepEqual(full.Lines, lines) {
				t.Errorf("snapshot tick %d、%d 行；want tick %d、%d 行", full.Tick, len(full.Lines), end.Tick, len(lines))
			}
		})
	}
}

func TestSetStyle(t *testing.T) {
	c := projectContent(t)
	r, ticks := start(t, c, "rapier", 2)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	finish(t, r, ticks, s)

	switchTo := func(style string) Snapshot {
		if err := r.SetStyle(context.Background(), s, style); err != nil {
			t.Fatal(err)
		}
		return snapshot(t, s)
	}
	mixed, brief := switchTo(content.StyleMixed), switchTo(content.StyleBrief)
	if brief.Style != content.StyleBrief || len(brief.Lines) != len(mixed.Lines) || len(brief.Lines) == 0 {
		t.Fatalf("風格 %q，%d 行；混合 %d 行", brief.Style, len(brief.Lines), len(mixed.Lines))
	}
	different := false
	for i, a := range mixed.Lines {
		b := brief.Lines[i]
		different = different || a.Text != b.Text
		a.Text, b.Text = "", ""
		a.DamageAt, b.DamageAt = 0, 0 // 傷害位置隨句子而不同
		a.MoveAt, b.MoveAt = nil, nil // 招式名稱的位置與長度也是
		a.MoveLen, b.MoveLen = 0, 0
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("第 %d 行順序或分類不同：%+v %+v", i, a, b)
		}
	}
	if !different || !slices.EqualFunc(mixed.Fighters, brief.Fighters, sameFighter) {
		t.Error("風格應只改變文字")
	}
	if got := switchTo("missing").Style; got != content.StyleMixed {
		t.Errorf("未知風格 = %q，want 混合", got)
	}
}

func TestSameSeedSameBattle(t *testing.T) {
	c := projectContent(t)
	fight := func() []Update {
		r, ticks := start(t, c, "great_axe", 7)
		s := join(t, r, content.StyleBrief)
		snapshot(t, s)
		return finish(t, r, ticks, s)
	}
	if !reflect.DeepEqual(fight(), fight()) {
		t.Error("相同種子結果不同")
	}
}

func TestSlowSubscriberDropped(t *testing.T) {
	c := projectContent(t)
	r, ticks := start(t, c, "sword_shield", 3)
	slow := join(t, r, content.StyleMixed)
	fast := join(t, r, content.StyleMixed)
	snapshot(t, fast)

	// 慢的訂閱者完全不讀，讓訊息塞滿緩衝。
	for range subscriberBuffer {
		if err := r.SetStyle(context.Background(), slow, content.StyleBrief); err != nil {
			t.Fatal(err)
		}
	}
	finish(t, r, ticks, fast) // 房間仍能打完
	count := 0
	for range slow.Messages() { // channel 已關閉才會結束
		count++
	}
	if count != subscriberBuffer {
		t.Errorf("慢的訂閱者收到 %d 則，want %d", count, subscriberBuffer)
	}
	if err := r.SetStyle(context.Background(), slow, content.StyleBrief); err != nil {
		t.Errorf("被移除後 SetStyle = %v", err)
	}
	if _, err := r.Leave(context.Background(), slow); err != nil {
		t.Errorf("被移除後 Leave = %v", err)
	}
}

func TestRoomClose(t *testing.T) {
	c := projectContent(t)
	r, err := New(c, []Hero{testHero(c, "rapier")}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx, nil)
	s := join(t, r, content.StyleMixed)
	snapshot(t, s)
	cancel()

	select {
	case <-r.done:
	case <-time.After(waitLimit):
		t.Fatal("房間沒有結束")
	}
	// 關閉前先送出中止爬塔的結束訊息。
	if u, ok := receive(t, s).Data.(Update); !ok || !u.Ended {
		t.Errorf("最後的訊息 = %+v", u)
	}
	if _, ok := <-s.Messages(); ok {
		t.Error("訂閱應已關閉")
	}
	if _, err := r.Join(context.Background(), PlayerID(0), content.StyleMixed); !errors.Is(err, ErrClosed) {
		t.Errorf("關閉後 Join = %v", err)
	}
}

func TestCommandContextCancelled(t *testing.T) {
	r, err := New(projectContent(t), []Hero{testHero(projectContent(t), "rapier")}, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// 房間沒有啟動，指令只能因 context 取消而返回。
	if _, err := r.Join(ctx, PlayerID(0), content.StyleMixed); !errors.Is(err, context.Canceled) {
		t.Errorf("Join = %v", err)
	}
}

func TestNewErrors(t *testing.T) {
	c := projectContent(t)
	rng := rand.New(rand.NewPCG(1, 1))
	if _, err := New(c, []Hero{testHero(c, "spoon")}, rng); !errors.Is(err, ErrUnknownWeapon) {
		t.Errorf("未知武器 = %v", err)
	}
	if _, err := New(c, nil, rng); err == nil {
		t.Error("沒有角色應回傳錯誤")
	}
	defender := testHero(c, "rapier")
	defender.Mode = combat.ModeDefend
	if _, err := New(c, []Hero{defender}, rng); err == nil {
		t.Error("全員自動防禦應回傳錯誤")
	}
	c.Rules.Tower.Layers[0].Monsters = [][]string{{"bear"}}
	if _, err := New(c, []Hero{testHero(c, "rapier")}, rng); err == nil {
		t.Error("怪物不存在應回傳錯誤")
	}
}

// returnWhenResting 在關卡打完進入整備點時讓全隊回城，讓只關心單一關卡的測試能走到這趟結束。
func returnWhenResting(t *testing.T, r *Room, u Update) {
	t.Helper()
	if u.Phase == string(PhaseRest) {
		if err := r.Return(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

// 戰報行帶卡片效果，目標是場上的參戰者；破綻與暈眩帶結束 tick，其他階段沒有。
func TestEffectsAndPhaseEnd(t *testing.T) {
	c := projectContent(t)
	r, ticks := start(t, c, "rapier", 2)
	s := join(t, r, content.StyleMixed)
	first := snapshot(t, s)
	ids := map[string]bool{}
	for _, f := range first.Fighters {
		ids[f.ID] = true
	}
	effects, ends := 0, 0
	for _, u := range finish(t, r, ticks, s) {
		for _, l := range u.Lines {
			if l.Effect == nil {
				continue
			}
			effects++
			if !ids[l.Effect.TargetID] {
				t.Errorf("效果目標 %q 不在場上", l.Effect.TargetID)
			}
		}
		for _, f := range u.Fighters {
			stunned := f.Phase == string(combat.PhaseBroken) || f.Phase == string(combat.PhaseStunned)
			switch {
			case stunned && f.PhaseEnd < u.Tick:
				t.Errorf("%s %s 結束 tick %d 早於目前 %d", f.Name, f.Phase, f.PhaseEnd, u.Tick)
			case !stunned && f.PhaseEnd != 0:
				t.Errorf("%s %s 不應有結束 tick：%d", f.Name, f.Phase, f.PhaseEnd)
			case stunned:
				ends++
			}
		}
	}
	if effects == 0 {
		t.Error("整場沒有任何卡片效果")
	}
	t.Logf("效果 %d 行，破綻狀態 %d 次", effects, ends)
}
