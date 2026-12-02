package gateway

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/s9891326/swordspire/internal/party"
)

// chat 讀訊息直到出現 chat.messages，略過隊伍狀態與戰鬥訊息。
func (c *client) chat() party.Chat {
	c.t.Helper()
	var chat party.Chat
	c.until(func(m message) bool {
		if m.Type != typeChatMessages {
			return false
		}
		if err := json.Unmarshal(m.Data, &chat); err != nil {
			c.t.Fatal(err)
		}
		return true
	})
	return chat
}

func TestChat(t *testing.T) {
	_, url := serve(t, Options{TickInterval: slowTicks.TickInterval, Rate: 1000, Burst: 1000, Live: true})
	token := newToken()
	leader, member := dial(t, url), dialAs(t, url, token)

	leader.send(`{"type":"chat.send","seq":1,"data":{"text":"有人嗎"}}`)
	leader.wantError(1, "not_in_party")

	formParty(t, leader, member)
	for i, data := range []string{`{}`, `{"text":" "}`, `{"text":"甲\n乙"}`, `{"text":1}`, `{"text":"嗨","name":"x"}`} {
		seq := int64(10 + i)
		leader.send(fmt.Sprintf(`{"type":"chat.send","seq":%d,"data":%s}`, seq, data))
		leader.wantError(seq, codeInvalidData)
	}

	leader.send(`{"type":"party.depart","seq":20,"data":{}}`)
	leader.departure()
	member.departure()
	member.send(`{"type":"chat.send","seq":21,"data":{"text":"<b>衝</b>"}}`)
	for _, c := range []*client{leader, member} {
		// 被拒絕的訊息沒有轉發，第一則就是戰鬥中的這一則。
		got := c.chat()
		if got.History || len(got.Messages) != 1 || got.Messages[0].Seq != 1 || got.Messages[0].Text != "<b>衝</b>" {
			t.Fatalf("聊天 = %+v", got)
		}
	}

	again := dialAs(t, url, token)
	if got := again.chat(); !got.History || len(got.Messages) != 1 || got.Messages[0].MemberID != "p2" {
		t.Fatalf("重連 = %+v", got)
	}
}
