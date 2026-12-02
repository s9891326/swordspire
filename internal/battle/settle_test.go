package battle

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/s9891326/swordspire/internal/content"
)

func TestSettle(t *testing.T) {
	c := projectContent(t)
	wolf := c.Monsters["gray_wolf"]
	tests := []struct {
		name    string
		hp      int
		err     error
		victory bool
	}{
		{"過關", c.Character.Base.HP, nil, true},
		{"全滅", 1, nil, false},
		{"保存失敗", c.Character.Base.HP, errors.New("資料庫故障"), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var results []Result
			settle := func(ctx context.Context, r Result) (Settlement, error) {
				if _, ok := ctx.Deadline(); !ok || ctx.Err() != nil {
					t.Errorf("結算的 context 應有時限且未取消：%v", ctx.Err())
				}
				results = append(results, r)
				return Settlement{Exp: r.Reward.Exp}, tt.err
			}
			arena := projectContent(t)
			if !tt.victory {
				def := arena.Monsters["gray_wolf"]
				def.Stats.HP = 1_000_000 // 確保撐不到擊敗怪物
				// 招式不可打斷，避免快攻一直打斷怪物而打不完。
				for _, m := range def.Moves {
					s := arena.Skills[m.SkillID]
					s.Interruptible = false
					arena.Skills[m.SkillID] = s
				}
				arena.Monsters["gray_wolf"] = def
			}
			hero := testHero(arena, "rapier")
			hero.HP = tt.hp
			hero.Settle = settle
			room, err := New(arena, []Hero{hero}, rand.New(rand.NewPCG(1, 1)))
			if err != nil {
				t.Fatal(err)
			}
			r, ticks := run(t, room)
			s := join(t, r, content.StyleMixed)
			snapshot(t, s)
			updates := finish(t, r, ticks, s)
			ticks <- time.Time{}
			flush(t, r)

			// 過關保存一次（經驗與熟練度），回城再保存一次（本趟收穫）；全滅只保存一次。
			wantCalls := 1
			if tt.victory {
				wantCalls = 2
			}
			if len(results) != wantCalls {
				t.Fatalf("結算 %d 次，want %d", len(results), wantCalls)
			}
			got := results[0]
			wantExp := 0
			if tt.victory {
				wantExp = wolf.Rewards.Exp
			}
			if got.Victory != tt.victory || got.Reward.Exp != wantExp || got.Reward.Coins != 0 {
				t.Errorf("結果 = %+v", got)
			}
			if tt.victory {
				if got.Hits == 0 {
					t.Error("命中段數應大於 0")
				}
				if back := results[1]; back.Reward.Coins != wolf.Rewards.Coins || back.Reward.Exp != 0 || back.Hits != 0 {
					t.Errorf("回城的結果 = %+v，want 帶回 %d 晶幣", back, wolf.Rewards.Coins)
				}
			}
			for _, u := range updates[:len(updates)-1] {
				if u.Settlement != nil {
					t.Fatal("結束前不應附結算")
				}
			}
			end := updates[len(updates)-1]
			if end.Settlement == nil || end.Settlement.Saved != (tt.err == nil) {
				t.Errorf("結算 = %+v", end.Settlement)
			}
		})
	}
}

// 新角色只會第一招劍技，仍要能打贏起始怪物。
func TestNewCharacterCanWin(t *testing.T) {
	c := projectContent(t)
	for id, w := range c.Weapons {
		wins := 0
		for seed := range uint64(100) {
			hero := testHero(c, id)
			hero.SkillIDs = w.SkillIDs[:1]
			var result Result
			hero.Settle = func(_ context.Context, res Result) (Settlement, error) {
				result = res
				return Settlement{}, nil
			}
			r, err := New(c, []Hero{hero}, rand.New(rand.NewPCG(seed, 1)))
			if err != nil {
				t.Fatal(err)
			}
			for range 6000 {
				r.step(context.Background())
				if _, ended := r.battle.Outcome(); ended {
					break
				}
			}
			if result.Victory {
				wins++
			}
		}
		t.Logf("%s 勝場 %d/100", id, wins)
		if wins < 90 {
			t.Errorf("%s 新角色 100 場只贏 %d 場", id, wins)
		}
	}
}
