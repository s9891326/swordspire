package battle

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"
)

// instantRoom 建立立即結算的房間並先訂閱；tick 不會自己前進。
func instantRoom(t *testing.T) (*Room, chan time.Time, *Subscriber, *recorder) {
	t.Helper()
	c := towerContent(t)
	rec := &recorder{}
	hero := strongHero(c, rec.settle)
	hero.Attack = 100000
	room, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(7, 1)), WithInstant())
	if err != nil {
		t.Fatal(err)
	}
	sub := room.Subscribe(PlayerID(0), "mixed")
	room, ticks := run(t, room)
	return room, ticks, sub, rec
}

// awaitRest 讀訊息直到收到整備點，回傳整備點之前的更新數與整備點內容。
func awaitRest(t *testing.T, s *Subscriber) (Update, Intermission) {
	t.Helper()
	var last Update
	for {
		m := receive(t, s)
		switch d := m.Data.(type) {
		case Snapshot:
			last = d.Update
		case Update:
			last = d
		case Intermission:
			return last, d
		}
	}
}

// 連續推進開打的更新帶有 advancing，單關繼續與停下後的更新沒有（UI-14）。
func TestUpdateAdvancing(t *testing.T) {
	for name, tt := range map[string]struct {
		proceed func(*Room, context.Context) error
		want    bool
	}{
		"繼續下一關": {(*Room).Continue, false},
		"連續推進":  {(*Room).Advance, true},
	} {
		t.Run(name, func(t *testing.T) {
			room, ticks, sub, _ := instantRoom(t)
			awaitRest(t, sub)
			for range room.content.Rules.RestMinTicks {
				ticks <- time.Time{}
			}
			if err := tt.proceed(room, context.Background()); err != nil {
				t.Fatal(err)
			}
			first, ok := receive(t, sub).Data.(Update)
			if !ok || first.Phase != string(PhaseFight) || first.Advancing != tt.want {
				t.Fatalf("開打的更新 = %+v", first)
			}
			if last, _ := awaitRest(t, sub); last.Advancing {
				t.Errorf("停下後仍標示連續推進：%+v", last)
			}
		})
	}
}

// 立即結算：沒有任何 tick 就送出整場戰報與整備點，下一層同樣立即打完。
func TestInstantStage(t *testing.T) {
	room, ticks, sub, _ := instantRoom(t)
	_ = ticks // 全程沒有送出任何 tick

	update, rest := awaitRest(t, sub)
	if update.Phase != string(PhaseRest) || update.Floor != 1 || rest.Cleared != 1 || rest.Next != 2 {
		t.Fatalf("第 1 層 = %+v / %+v，want 整備點", update, rest)
	}
	if len(update.Lines) == 0 {
		t.Error("沒有送出戰報")
	}
	for _, f := range update.Fighters {
		if f.Team == monsterTeam && f.HP != 0 {
			t.Errorf("%s HP = %d，want 0", f.Name, f.HP)
		}
	}

	for range room.content.Rules.RestMinTicks {
		ticks <- time.Time{}
	}
	if err := room.Continue(context.Background()); err != nil {
		t.Fatal(err)
	}
	update, rest = awaitRest(t, sub)
	if update.Floor != 2 || rest.Cleared != 2 {
		t.Errorf("第 2 層 = %+v / %+v，want 立即打完", update, rest)
	}
}
