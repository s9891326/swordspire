package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

// fakeCharacters 讓每個帳號都有一名學會全部細劍劍技的角色，並記下結算。
type fakeCharacters struct {
	sheet account.Sheet

	mu        sync.Mutex
	gains     []account.Gain
	getErr    error
	settleErr error
	equipErr  error
}

func newFakeCharacters(c *content.Content) *fakeCharacters {
	base := c.Character.Base
	return &fakeCharacters{sheet: account.Sheet{
		Character: account.Character{Name: "測試者", WeaponID: "rapier", Level: 1},
		Stats: account.Stats{
			HP: base.HP, SP: base.SP, Attack: 8, Defense: 4,
			Strength: base.Strength, Agility: base.Agility,
		},
		SkillIDs: c.Weapons["rapier"].SkillIDs,
	}}
}

func (f *fakeCharacters) Get(context.Context, int64) (account.Sheet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sheet, f.getErr
}

func (f *fakeCharacters) Settle(_ context.Context, _ int64, g account.Gain) (account.Progress, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gains = append(f.gains, g)
	if g.Exp == 0 { // 只有拿到經驗的那次保存才會升級
		return account.Progress{Level: 2}, f.settleErr
	}
	return account.Progress{Level: 2, LevelsGained: 1, PointsGained: 3, Unlocked: []string{"triple_thrust"}}, f.settleErr
}

func (f *fakeCharacters) setGetErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getErr = err
}

func (f *fakeCharacters) settled() []account.Gain {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]account.Gain(nil), f.gains...)
}

func projectContent(t *testing.T) *content.Content {
	t.Helper()
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBattleSettlesOnce(t *testing.T) {
	tests := []struct {
		name      string
		settleErr error
		saved     bool
	}{
		{"保存成功", nil, true},
		{"保存失敗", errors.New("資料庫故障"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := projectContent(t)
			characters := newFakeCharacters(c)
			characters.settleErr = tt.settleErr
			_, url := serveWith(t, c, characters, fast)
			client := dial(t, url)
			client.send(`{"type":"battle.start","seq":1,"data":{}}`)
			first := client.snapshot()
			if first.Fighters[0].Name != "測試者" || first.Settlement != nil {
				t.Fatalf("初始狀態 = %+v", first)
			}
			end, _ := client.untilEnd(0)
			s := end.Settlement
			if s == nil || s.Saved != tt.saved {
				t.Fatalf("結算 = %+v", s)
			}
			gains := characters.settled()
			if len(gains) != 2 || gains[0].WeaponID != "rapier" || gains[0].Proficiency == 0 || !end.Victory ||
				gains[0].Exp != c.Monsters["gray_wolf"].Rewards.Exp {
				t.Fatalf("結算內容 = %+v", gains)
			}
			if tt.saved && (s.Level != 2 || s.Exp != gains[0].Exp || len(s.Unlocked) != 1 || s.Unlocked[0] != "三連突刺") {
				t.Errorf("結算訊息 = %+v", s)
			}

			// 分出勝負後重新取得完整狀態不會再結算一次，且仍附結算結果。
			client.send(`{"type":"report.style","seq":2,"data":{"style":"brief"}}`)
			var again battle.Snapshot
			if err := json.Unmarshal(client.receive().Data, &again); err != nil {
				t.Fatal(err)
			}
			if again.Settlement == nil || len(characters.settled()) != 2 {
				t.Errorf("snapshot 結算 = %+v，次數 %d（過關與回城各一次）", again.Settlement, len(characters.settled()))
			}
		})
	}
}

func TestBattleStartWithoutCharacter(t *testing.T) {
	c := projectContent(t)
	tests := []struct {
		name string
		err  error
		code string
	}{
		{"沒有角色", account.ErrNoCharacter, codeNoCharacter},
		{"讀取失敗", errors.New("資料庫故障"), codeInternal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			characters := newFakeCharacters(c)
			characters.getErr = tt.err
			_, url := serveWith(t, c, characters, slowTicks)
			client := dial(t, url)
			client.send(`{"type":"battle.start","seq":1,"data":{}}`)
			client.wantError(1, tt.code)
		})
	}
}

// Equip 回傳目前的角色，換裝失敗時回傳 equipErr。
func (f *fakeCharacters) Equip(context.Context, int64, int64, account.Slot) (account.Sheet, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.sheet, f.equipErr
}
