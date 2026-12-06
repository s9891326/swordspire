package gateway

import (
	"strconv"
	"testing"

	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/content"
)

// 整備點喝藥與自動補給的訊息驗證。
func TestRunPotion(t *testing.T) {
	c := projectContent(t)
	// 固定踩陷阱，確認出發前設定的自動補給有帶進房間。
	c.Rules.StageEventChance = 1
	c.Events = map[string]content.StageEvent{"pit": {ID: "pit", Name: "陷阱", Kind: content.EventTrap, Line: "踩空了", Weight: 1, HPRatio: 0.7}}
	chars := newFakeCharacters(c)
	chars.sheet.Items = map[string]int{"healing_potion": 2}
	_, url := serveWith(t, c, chars, fast)
	client := dial(t, url)
	client.autoReturn = false

	// 還沒出發也能設定自動補給；不合法的內容拒絕。
	client.send(`{"type":"run.refill","seq":1,"data":{"percent":33}}`)
	client.wantError(1, codeInvalidData)
	client.send(`{"type":"run.refill","seq":2,"data":{}}`)
	client.wantError(2, codeInvalidData)
	client.send(`{"type":"run.potion","seq":3,"data":{"have":2}}`)
	client.wantError(3, codeNoBattle)

	client.send(`{"type":"run.refill","seq":4,"data":{"percent":50}}`)
	client.send(`{"type":"battle.start","seq":5,"data":{}}`)
	client.snapshot()
	im := client.untilRest()
	client.send(`{"type":"run.refill","seq":6,"data":{"percent":0}}`)
	client.send(`{"type":"run.potion","seq":7,"data":{}}`)
	client.wantError(7, codeInvalidData)
	client.send(`{"type":"run.potion","seq":8,"data":{"have":99}}`)
	client.wantError(8, codePotionChanged)
	if im.Potions != 1 {
		t.Fatalf("藥水 = %d", im.Potions)
	}
}

// 整備點換裝的訊息驗證：內容不合法、不在整備點、被拒絕與成功。
func TestRunEquip(t *testing.T) {
	c := projectContent(t)
	chars := newFakeCharacters(c)
	_, url := serveWith(t, c, chars, fast)
	client := dial(t, url)
	client.autoReturn = false

	client.send(`{"type":"run.equip","seq":1,"data":{"equipment_id":5,"slot":"main_hand"}}`)
	client.wantError(1, codeNoBattle)
	client.send(`{"type":"battle.start","seq":2,"data":{}}`)
	client.snapshot()
	client.send(`{"type":"run.equip","seq":3,"data":{"equipment_id":5,"slot":"main_hand"}}`)
	client.wantError(3, codeNotResting)
	client.untilRest()

	for seq, data := range map[int]string{4: `{}`, 5: `{"equipment_id":0,"slot":"main_hand"}`, 6: `{"equipment_id":5,"slot":"body"}`, 7: `{"equipment_id":5,"slot":"main_hand","x":1}`} {
		client.send(`{"type":"run.equip","seq":` + strconv.Itoa(seq) + `,"data":` + data + `}`)
		client.wantError(int64(seq), codeInvalidData)
	}

	chars.mu.Lock()
	chars.equipErr = &account.InputError{Message: "這件裝備不能搭配目前的武器"}
	chars.mu.Unlock()
	client.send(`{"type":"run.equip","seq":8,"data":{"equipment_id":5,"slot":"off_hand"}}`)
	client.wantError(8, codeEquipRejected)

	chars.mu.Lock()
	chars.equipErr = nil
	chars.mu.Unlock()
	client.send(`{"type":"run.equip","seq":9,"data":{"equipment_id":5,"slot":"main_hand"}}`)
	// 成功時整備點訊息會重送。
	client.untilRest()
}
