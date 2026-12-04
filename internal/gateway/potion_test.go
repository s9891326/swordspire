package gateway

import (
	"testing"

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
