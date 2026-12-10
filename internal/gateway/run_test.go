package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/party"
)

// untilRest 讀到整備點訊息為止，略過其他訊息；不會自動回城。
func (c *client) untilRest() battle.Intermission {
	c.t.Helper()
	for {
		_, data, err := c.conn.Read(c.ctx)
		if err != nil {
			c.t.Fatal(err)
		}
		var m message
		if err := json.Unmarshal(data, &m); err != nil {
			c.t.Fatal(err)
		}
		if m.Type != battle.TypeIntermission {
			continue
		}
		var im battle.Intermission
		if err := json.Unmarshal(m.Data, &im); err != nil {
			c.t.Fatal(err)
		}
		return im
	}
}

// 整備點的操作只有在整備點可用；單人出戰時本人就是決定者。
func TestRunSolo(t *testing.T) {
	c := projectContent(t)
	c.Rules.RestMinTicks = 1_000_000 // 讓「太早繼續」不受時間影響
	c.Rules.StageEventChance = 0     // 寶箱事件會讓收穫晶幣多於怪物獎勵
	_, url := serveWith(t, c, newFakeCharacters(c), fast)
	client := dial(t, url)
	client.autoReturn = false

	client.send(`{"type":"run.continue","seq":1,"data":{}}`)
	client.wantError(1, codeNoBattle)

	client.send(`{"type":"battle.start","seq":2,"data":{}}`)
	client.snapshot()
	im := client.untilRest()
	if im.Cleared != 1 || im.Next != 2 || im.Haul.Coins != c.Monsters["gray_wolf"].Rewards.Coins {
		t.Fatalf("整備點 = %+v", im)
	}

	tests := []struct {
		name, send, code string
		seq              int64
	}{
		{"太早繼續", `{"type":"run.continue","seq":3,"data":{}}`, codeTooSoon, 3},
		{"全員自動防禦", `{"type":"run.mode","seq":4,"data":{"mode":"defend"}}`, codeNoAttacker, 4},
		{"未知模式", `{"type":"run.mode","seq":5,"data":{"mode":"fly"}}`, codeInvalidData, 5},
		{"模式欄位錯誤", `{"type":"run.mode","seq":6,"data":{"style":"x"}}`, codeInvalidData, 6},
		{"繼續帶了資料", `{"type":"run.continue","seq":7,"data":{"x":1}}`, codeInvalidData, 7},
		{"太早連續推進", `{"type":"run.advance","seq":14,"data":{}}`, codeTooSoon, 14},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client.t = t
			client.send(tt.send)
			client.wantError(tt.seq, tt.code)
		})
	}
	client.t = t

	client.send(`{"type":"run.return","seq":8,"data":{}}`)
	var end battle.Update
	client.until(func(m message) bool {
		if m.Type != battle.TypeEvents {
			return false
		}
		if err := json.Unmarshal(m.Data, &end); err != nil {
			t.Fatal(err)
		}
		return end.Ended
	})
	if !end.Victory || end.Settlement == nil || end.Settlement.Coins != c.Monsters["gray_wolf"].Rewards.Coins {
		t.Errorf("回城後 = %+v", end)
	}
	client.send(`{"type":"run.return","seq":9,"data":{}}`)
	client.wantError(9, codeNotResting)
}

// 繼續與回城只有隊長能決定，隊員只能改自己的模式。
func TestRunPartyLeaderDecides(t *testing.T) {
	c := projectContent(t)
	_, url := serveWith(t, c, newFakeCharacters(c), fast)
	leader, member := dial(t, url), dial(t, url)
	formParty(t, leader, member)
	leader.autoReturn = false
	leader.send(`{"type":"party.depart","seq":3,"data":{}}`)
	leader.departure()
	member.departure()
	leader.untilRest()
	member.untilRest()

	member.send(`{"type":"run.continue","seq":10,"data":{}}`)
	member.wantError(10, codeNotLeader)
	member.send(`{"type":"run.return","seq":11,"data":{}}`)
	member.wantError(11, codeNotLeader)
	member.send(`{"type":"run.advance","seq":14,"data":{}}`)
	member.wantError(14, codeNotLeader)

	member.send(`{"type":"run.mode","seq":12,"data":{"mode":"defend"}}`)
	got := leader.partyUntil(func(s party.State) bool {
		return s.Party != nil && s.Party.Members[1].Mode == "defend"
	})
	if !got.Party.InBattle {
		t.Errorf("整備點仍屬於這趟：%+v", got.Party)
	}

	leader.send(`{"type":"run.return","seq":13,"data":{}}`)
	back := leader.partyUntil(func(s party.State) bool { return s.Reason == party.ReasonReturned })
	if back.Party.InBattle || back.Party.Members[1].Mode != "defend" {
		t.Errorf("回城後 = %+v", back.Party)
	}
}

// 回城時重讀結算後的角色：隊伍顯示新的等級，不必重組就能從新解鎖的起始關出發（PTY-03）。
func TestRunReturnRefreshesProfile(t *testing.T) {
	c := projectContent(t)
	chars := newFakeCharacters(c)
	_, url := serveWith(t, c, chars, fast)
	leader, member := dial(t, url), dial(t, url)
	formParty(t, leader, member)
	leader.autoReturn = false
	leader.send(`{"type":"party.depart","seq":3,"data":{}}`)
	leader.departure()
	member.departure()
	leader.untilRest()
	member.untilRest()

	// 模擬這趟結算後升級並解鎖檢查點。
	unlocked := []int{c.Rules.Tower.StagesPerLayer}
	starts := c.Rules.Tower.StartStages(unlocked)
	checkpoint := starts[len(starts)-1]
	if checkpoint == 1 {
		t.Fatalf("第 1 層沒有可解鎖的起始關：%v", starts)
	}
	chars.mu.Lock()
	chars.sheet.Level, chars.sheet.UnlockedStages = 7, unlocked
	chars.mu.Unlock()

	leader.send(`{"type":"run.return","seq":13,"data":{}}`)
	back := member.partyUntil(func(s party.State) bool { return s.Reason == party.ReasonReturned })
	if !slices.Contains(back.Party.Floors, checkpoint) {
		t.Errorf("回城可選起始關 = %v，want 含 %d", back.Party.Floors, checkpoint)
	}
	for _, m := range back.Party.Members {
		if m.Level != 7 || m.Weapon != c.Weapons["rapier"].Name {
			t.Errorf("回城成員 = %+v", m)
		}
	}
	leader.send(fmt.Sprintf(`{"type":"party.floor","seq":14,"data":{"floor":%d}}`, checkpoint))
	leader.partyUntil(func(s party.State) bool { return s.Party != nil && s.Party.Floor == checkpoint })
}

// 從出發到回城都算爬塔中，回城之後才能整理角色。
func TestInRun(t *testing.T) {
	c := projectContent(t)
	g, url := serveWith(t, c, newFakeCharacters(c), fast)
	token := newToken()
	var id int64
	if _, err := fmt.Sscanf(token, "%d:", &id); err != nil {
		t.Fatal(err)
	}
	client := dialAs(t, url, token)
	client.autoReturn = false
	if g.InRun(id) {
		t.Fatal("出發前不該算爬塔中")
	}
	client.send(`{"type":"battle.start","seq":1,"data":{}}`)
	client.snapshot()
	client.untilRest()
	if !g.InRun(id) {
		t.Error("整備點仍是爬塔中")
	}
	client.send(`{"type":"run.return","seq":2,"data":{}}`)
	client.until(func(m message) bool {
		return m.Type == battle.TypeEvents && strings.Contains(string(m.Data), `"ended":true`)
	})
	if g.InRun(id) {
		t.Error("回城後不該算爬塔中")
	}
}

// runLog 記錄閘道交給排行榜的爬塔紀錄。
type runLog struct {
	mu   sync.Mutex
	runs []account.TowerRun
}

func (l *runLog) Record(_ context.Context, run account.TowerRun) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.runs = append(l.runs, run)
	return nil
}

// 一趟結束時把隊員的帳號與武器交給排行榜（WLD-16）。
func TestRunRecorded(t *testing.T) {
	c := projectContent(t)
	c.Rules.StageEventChance = 0
	logs := &runLog{}
	opts := fast
	opts.Runs = logs
	_, url := serveWith(t, c, newFakeCharacters(c), opts)
	client := dial(t, url)
	client.autoReturn = false

	client.send(`{"type":"battle.start","seq":1,"data":{}}`)
	client.snapshot()
	client.untilRest()
	client.send(`{"type":"run.return","seq":2,"data":{}}`)
	client.until(func(m message) bool {
		var u battle.Update
		return m.Type == battle.TypeEvents && json.Unmarshal(m.Data, &u) == nil && u.Ended
	})

	logs.mu.Lock()
	defer logs.mu.Unlock()
	if len(logs.runs) != 1 {
		t.Fatalf("紀錄 = %+v，want 1 筆", logs.runs)
	}
	run := logs.runs[0]
	if run.StartFloor != 1 || run.BestFloor != 1 || run.EndFloor != 1 || run.Wiped || len(run.Members) != 1 ||
		run.Members[0].AccountID == 0 || run.Members[0].Name == "" || run.Members[0].Weapon == "" {
		t.Errorf("紀錄 = %+v", run)
	}
}

// 戰鬥中隊長撤退：這趟結束並註明撤退，角色可立刻再出戰；整備點不能撤退。
func TestRunRetreat(t *testing.T) {
	c := projectContent(t)
	wolf := c.Monsters["gray_wolf"]
	wolf.Stats.HP, wolf.Stats.Attack = 1_000_000_000, 0 // 雙方都打不倒對方
	c.Monsters["gray_wolf"] = wolf
	_, url := serveWith(t, c, newFakeCharacters(c), slowTicks)
	client := dial(t, url)
	client.autoReturn = false

	client.send(`{"type":"run.retreat","seq":1,"data":{}}`)
	client.wantError(1, codeNoBattle)
	client.send(`{"type":"battle.start","seq":2,"data":{}}`)
	client.snapshot()
	client.send(`{"type":"run.retreat","seq":3,"data":{"x":1}}`)
	client.wantError(3, codeInvalidData)
	client.send(`{"type":"run.retreat","seq":4,"data":{}}`)
	var end battle.Update
	client.until(func(m message) bool {
		if m.Type != battle.TypeEvents {
			return false
		}
		if err := json.Unmarshal(m.Data, &end); err != nil {
			t.Fatal(err)
		}
		return end.Ended
	})
	if !end.Victory || end.Retreat != battle.RetreatOrder || end.Settlement == nil {
		t.Fatalf("撤退後 = %+v", end)
	}
	client.send(`{"type":"run.retreat","seq":5,"data":{}}`)
	client.wantError(5, codeNotFighting)
	client.send(`{"type":"battle.start","seq":6,"data":{}}`)
	client.snapshot()
}

func (l *runLog) RecordFirstClear(context.Context, int, []account.RunMember) error { return nil }
