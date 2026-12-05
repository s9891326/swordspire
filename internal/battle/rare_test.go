package battle

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

const rabbit = "amber_rabbit"

func TestRareContent(t *testing.T) {
	c := towerContent(t)
	rare := c.Rules.Tower.Rare
	if rare == nil || rare.MonsterID != rabbit || rare.Chance != 0.05 {
		t.Fatalf("稀有怪設定 = %+v", rare)
	}
	m := c.Monsters[rabbit]
	if m.Stats != (content.Stats{HP: 200, Attack: 8, Defense: 20}) || m.FleeAfter != 150 ||
		!slices.Equal(m.Weaknesses, []content.AttackType{content.Pierce}) || len(m.Moves) != 1 ||
		m.Rewards != (content.Rewards{Exp: 30, Coins: 20}) {
		t.Errorf("琥珀角兔 = %+v", m)
	}
	if meat := c.Items["amber_rabbit_meat"]; meat.Price != 0 || meat.SellPrice != 150 {
		t.Errorf("琥珀兔肉 = %+v", meat)
	}
}

func TestRareSpawn(t *testing.T) {
	tests := []struct {
		name     string
		floor    int
		min, max int // 400 個種子中出現稀有怪的次數
	}{
		{name: "一般關約 5%", floor: 1, min: 8, max: 36},
		{name: "BOSS 關不出現", floor: 10},
	}
	c := towerContent(t)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := 0
			for seed := uint64(1); seed <= 400; seed++ {
				r, err := New(c, []Hero{testHero(c, "spear")}, rand.New(rand.NewPCG(seed, 1)), WithFloor(tt.floor))
				if err != nil {
					t.Fatal(err)
				}
				// 房間尚未啟動，可以直接讀狀態。
				if slices.ContainsFunc(r.states(), func(f Fighter) bool { return f.Name == c.Monsters[rabbit].Name }) {
					n++
				}
			}
			if n < tt.min || n > tt.max {
				t.Errorf("出現 %d 次，want %d～%d", n, tt.min, tt.max)
			}
		})
	}
}

// 必定出現稀有怪時：擊倒有獎勵與兔肉；逃走沒有任何獎勵，過關要等牠離場。
func TestRareOutcome(t *testing.T) {
	tests := []struct {
		name  string
		hp    int
		fled  bool
		exp   int
		kills int
	}{
		{name: "擊倒", hp: 1, exp: 50, kills: 1},
		{name: "逃走", hp: 1_000_000, fled: true, exp: 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := projectContent(t)
			c.Rules.Tower.Rare = &content.Rare{MonsterID: rabbit, Chance: 1}
			c.Rules.StageEventChance = 0 // 關卡間事件的收穫會混進本趟晶幣
			m := c.Monsters[rabbit]
			m.Stats.HP = tt.hp
			c.Monsters[rabbit] = m
			rec := &recorder{}
			room, err := New(c, []Hero{strongHero(c, rec.settle)}, rand.New(rand.NewPCG(1, 1)), WithInstant())
			if err != nil {
				t.Fatal(err)
			}
			sub := room.Subscribe(PlayerID(0), "mixed")
			room, _ = run(t, room)
			update, _ := awaitRest(t, sub)
			flush(t, room)
			if tt.fled && update.Tick != int(m.FleeAfter) {
				t.Errorf("過關 tick = %d，want %d", update.Tick, m.FleeAfter)
			}
			if got := slices.Contains(enemies(room), m.Name); got == tt.fled {
				t.Errorf("狀態列有琥珀角兔 = %v", got)
			}
			var text strings.Builder
			for _, l := range update.Lines {
				text.WriteString(l.Text + "\n")
			}
			if got := strings.Contains(text.String(), "[逃跑]"); got != tt.fled {
				t.Errorf("戰報有逃跑 = %v\n%s", got, text.String())
			}
			if err := room.Return(context.Background()); err != nil {
				t.Fatal(err)
			}
			<-room.Over()
			got := rec.all()
			if len(got) != 2 {
				t.Fatalf("保存 %d 次", len(got))
			}
			if got[0].Reward.Exp != tt.exp || got[0].Kills[rabbit] != tt.kills {
				t.Errorf("過關結算 = %+v", got[0])
			}
			if n := got[1].Reward.Items["amber_rabbit_meat"]; n != tt.kills {
				t.Errorf("琥珀兔肉 = %d，want %d", n, tt.kills)
			}
			// 灰脊狼 12 晶幣，琥珀角兔 20 晶幣。
			if want := 12 + 20*tt.kills; got[1].Reward.Coins != want {
				t.Errorf("晶幣 = %d，want %d", got[1].Reward.Coins, want)
			}
		})
	}
}

// 稀有怪的能力值與獎勵不隨層與關成長。
func TestRareNotScaled(t *testing.T) {
	c := towerContent(t)
	c.Rules.Tower.Rare = &content.Rare{MonsterID: rabbit, Chance: 1}
	for _, floor := range []int{1, 99, c.Rules.Tower.At(2, 99)} {
		r, err := New(c, []Hero{testHero(c, "spear")}, rand.New(rand.NewPCG(1, 1)), WithFloor(floor))
		if err != nil {
			t.Fatal(err)
		}
		states := r.states()
		got := states[len(states)-1]
		if got.Name != c.Monsters[rabbit].Name || got.MaxHP != c.Monsters[rabbit].Stats.HP {
			t.Errorf("第 %d 關的稀有怪 = %s HP %d", floor, got.Name, got.MaxHP)
		}
		if rewards := r.opponents[len(r.opponents)-1].Rewards; rewards != c.Monsters[rabbit].Rewards {
			t.Errorf("第 %d 關的稀有怪獎勵 = %+v", floor, rewards)
		}
	}
}
