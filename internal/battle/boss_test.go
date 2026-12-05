package battle

import (
	"context"

	"math/rand/v2"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/combat"
)

// 赤斧犬人王：部位破壞、召喚、最後一擊的事件、掉落與狀態都會出現在房間的輸出中。
func TestBossMechanics(t *testing.T) {
	c := flatContent(t)
	var seen struct{ parts, summoned, lastHit int }
	for seed := uint64(1); seed <= 6; seed++ {
		heroes := recommendedParty(c)
		recs := make([]*recorder, len(heroes))
		for i := range heroes {
			recs[i] = &recorder{}
			heroes[i].Settle = recs[i].settle
		}
		room, err := New(c, heroes, rand.New(rand.NewPCG(seed, 1)), WithFloor(kingStage), WithInstant())
		if err != nil {
			t.Fatal(err)
		}
		sub := room.Subscribe(PlayerID(0), "mixed")
		room, _ = run(t, room)
		update, _ := awaitRest(t, sub)
		flush(t, room)
		// 掉落進本趟收穫，回城時才入帳。
		if err := room.Return(context.Background()); err != nil {
			t.Fatal(err)
		}
		<-room.Over()

		broken := map[string]int{} // 部位名稱 → 破壞次數
		var killer string
		summoned := 0
		for _, e := range room.events {
			switch e.Kind {
			case combat.EventPartBroken:
				broken[e.Part]++
			case combat.EventSummoned:
				summoned++
			case combat.EventLastHit:
				killer = e.ActorID
			}
		}
		for part, n := range broken {
			if n != 1 {
				t.Errorf("seed %d: 部位 %s 破壞 %d 次，want 1", seed, part, n)
			}
		}
		seen.parts += len(broken)
		seen.summoned += summoned
		if killer == "" {
			t.Fatalf("seed %d: 沒有最後一擊事件", seed)
		}
		seen.lastHit++

		hearts := 0
		for i, rec := range recs {
			got := rec.all()
			if len(got) == 0 {
				t.Fatalf("seed %d: %s 沒有結算", seed, PlayerID(i))
			}
			items := got[len(got)-1].Reward.Items
			if items["king_heart"] > 0 {
				hearts += items["king_heart"]
				if PlayerID(i) != killer {
					t.Errorf("seed %d: %s 拿到最後一擊獎勵，擊倒者是 %s", seed, PlayerID(i), killer)
				}
			}
			// 部位掉落機率 1：破壞了就全隊都拿到，沒破壞就沒有。
			for part, item := range map[string]string{"腰間太刀": "king_claw", "赤斧": "king_tusk"} {
				if want := min(broken[part], 1); items[item] != want {
					t.Errorf("seed %d: %s 的 %s = %d，want %d", seed, PlayerID(i), item, items[item], want)
				}
			}
		}
		if hearts != 1 {
			t.Errorf("seed %d: 犬王心核共 %d 件，want 1", seed, hearts)
		}

		// 戰報：三種事件各有句型。
		var text strings.Builder
		for _, l := range update.Lines {
			text.WriteString(l.Text + "\n")
		}
		for _, want := range []string{"[最後一擊]", "[召喚 犬人衛兵]", " 破壞]"} {
			if !strings.Contains(text.String(), want) {
				t.Errorf("seed %d: 戰報沒有 %q", seed, want)
			}
		}

		// 狀態列：BOSS 帶部位，召喚出的小怪也在名單上並已倒地。
		var kingParts, cubs int
		for _, f := range update.Fighters {
			if f.Name == "赤斧犬人王" {
				kingParts = len(f.Parts)
			}
			if strings.Contains(f.Name, "衛兵") {
				cubs++
				if f.Team != monsterTeam || f.HP != 0 {
					t.Errorf("seed %d: 小怪 %+v，want 敵方且已倒地", seed, f)
				}
			}
		}
		if kingParts != 2 || cubs != summoned {
			t.Errorf("seed %d: BOSS 部位 %d、小怪 %d（召喚 %d 次），want 2 個部位、小怪與召喚數相同", seed, kingParts, cubs, summoned)
		}
	}
	t.Logf("6 場：部位破壞 %d 次、召喚 %d 隻、最後一擊 %d 次", seen.parts, seen.summoned, seen.lastHit)
	if seen.parts == 0 || seen.summoned == 0 {
		t.Errorf("6 場都沒有破壞部位或召喚：%+v", seen)
	}
}
