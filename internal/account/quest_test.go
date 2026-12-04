package account

import (
	"context"
	"errors"
	"testing"
)

func TestQuests(t *testing.T) {
	ctx := context.Background()
	s, _, _ := newCharacters(t)
	sheet, err := s.Create(ctx, 1, "小雪", "rapier")
	if err != nil {
		t.Fatal(err)
	}
	state := func(sheet Sheet, id string) QuestView {
		t.Helper()
		for _, v := range s.Quests(sheet) {
			if v.Quest.ID == id {
				return v
			}
		}
		t.Fatalf("沒有任務 %s", id)
		return QuestView{}
	}
	rejected := func(id string) {
		t.Helper()
		var input *InputError
		if _, err := s.ClaimQuest(ctx, 1, id); !errors.As(err, &input) {
			t.Errorf("領取 %s = %v，want InputError", id, err)
		}
	}
	claim := func(id string) Sheet {
		t.Helper()
		got, err := s.ClaimQuest(ctx, 1, id)
		if err != nil {
			t.Fatalf("領取 %s: %v", id, err)
		}
		return got
	}

	if got := state(sheet, "guide_first_battle"); got.State != QuestActive || got.Progress != 0 {
		t.Errorf("新角色的引導 = %+v", got)
	}
	rejected("guide_first_battle") // 尚未達成
	rejected("guide_attributes")   // 前置未完成
	rejected("nothing")

	// 新手引導第一步：打倒灰脊狼（經驗 20），領獎後剛好升到 2 級拿到屬性點。
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Exp: 20, Kills: map[string]int{"gray_wolf": 1}}); err != nil {
		t.Fatal(err)
	}
	first := claim("guide_first_battle")
	if first.Level != 2 || first.UnspentPoints == 0 || first.Coins != 20 {
		t.Errorf("第一步獎勵後 = 等級 %d 屬性點 %d 晶幣 %d", first.Level, first.UnspentPoints, first.Coins)
	}
	// 重送領獎不重複發放。
	if again := claim("guide_first_battle"); again.Coins != 20 || again.Exp != first.Exp {
		t.Errorf("重送後晶幣 = %d", again.Coins)
	}

	allocated, err := s.Allocate(ctx, 1, Points{Luck: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := state(allocated, "guide_attributes"); got.State != QuestReady {
		t.Errorf("分配後 = %+v", got)
	}
	claim("guide_attributes")
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Record: Record{HighestFloor: 2}}); err != nil {
		t.Fatal(err)
	}
	claim("guide_second_floor") // 附兩根灰狼獠牙
	crafted, err := craftN(ctx, s, "req-quest-1", "craft_healing_potion", 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := state(crafted, "guide_craft"); got.State != QuestReady {
		t.Errorf("製作後 = %+v", got)
	}
	claim("guide_craft")

	// 蒐集任務領獎時扣除素材，重送不再扣。
	if _, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Items: map[string]int{"wolf_fang": 10}}); err != nil {
		t.Fatal(err)
	}
	before, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	claim("gather_fangs")
	after := claim("gather_fangs")
	if got := before.Items["wolf_fang"] - after.Items["wolf_fang"]; got != 5 {
		t.Errorf("扣除獠牙 %d，want 5", got)
	}

	// 討伐任務的進度不超過目標數量。
	done, err := s.Settle(ctx, 1, Gain{WeaponID: "rapier", Kills: map[string]int{"gray_wolf": 30}})
	if err != nil {
		t.Fatal(err, done)
	}
	last, err := s.Get(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got := state(last, "hunt_wolves"); got.State != QuestReady || got.Progress != 10 {
		t.Errorf("討伐 = %+v", got)
	}
}
