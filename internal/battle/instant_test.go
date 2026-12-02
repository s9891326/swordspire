package battle

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/combat"
)

// instantRoom 建立立即結算的房間並先訂閱；tick 不會自己前進。
func instantRoom(t *testing.T, wear int) (*Room, chan time.Time, *Subscriber, *recorder) {
	t.Helper()
	c := towerContent(t)
	c.Rules.WeaponWear.Basic, c.Rules.WeaponWear.Skill = 1, wear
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

// 立即結算：沒有任何 tick 就送出整場戰報與整備點，下一層同樣立即打完。
func TestInstantStage(t *testing.T) {
	room, ticks, sub, rec := instantRoom(t, 1)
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

	// 耐久：普通攻擊與劍技各 1，所以消耗等於出手次數。
	var attacks int
	flush(t, room)
	for _, e := range room.events {
		if e.Kind == combat.EventActionStarted && e.ImpactTick > 0 && e.ActorID == PlayerID(0) {
			attacks++
		}
	}
	if got := rec.all(); len(got) != 1 || got[0].Wear != attacks || attacks == 0 {
		t.Errorf("結算 = %+v，want Wear = %d", got, attacks)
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

// 劍技每次消耗的耐久比普通攻擊多；同一個種子的戰鬥不受耐久規則影響。
func TestSkillWearsMore(t *testing.T) {
	var wear [2]int
	for i, skill := range []int{1, 5} {
		_, _, sub, rec := instantRoom(t, skill)
		awaitRest(t, sub)
		wear[i] = rec.all()[0].Wear
	}
	if wear[1] <= wear[0] {
		t.Errorf("劍技 5 點的消耗 = %d，劍技 1 點 = %d，want 前者較多", wear[1], wear[0])
	}
}

// 在 content 的 yaml 覆寫某招式的 wear 時，以覆寫為準。
func TestSkillWearOverride(t *testing.T) {
	c := towerContent(t)
	skill := c.Skills["heart_pierce"]
	skill.Wear = 7
	c.Skills["heart_pierce"] = skill
	rules := c.Rules.WeaponWear
	if got := rules.SkillWear(skill); got != 7 {
		t.Errorf("覆寫 = %d，want 7", got)
	}
	if got := rules.SkillWear(c.Skills["meteor_thrust"]); got != rules.Skill {
		t.Errorf("預設 = %d，want %d", got, rules.Skill)
	}
}
