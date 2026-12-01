package party

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// drain 讀完 c 目前累積的訊息，回傳其中的聊天。
func drain(c *Client) []Chat {
	var chats []Chat
	for {
		select {
		case s, ok := <-c.States():
			if !ok {
				return chats
			}
			if s.Chat != nil {
				chats = append(chats, *s.Chat)
			}
		default:
			return chats
		}
	}
}

func TestSay(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 3, false)
	outsider := s.Connect(99)
	for _, c := range clients {
		drain(c)
	}

	must(t, s.Say(clients[1], "  大家好  "))
	must(t, s.Say(clients[0], "<b>出發</b>"))
	want := []ChatMessage{
		{Seq: 1, MemberID: "p2", Name: "角色2", Text: "大家好"},
		{Seq: 2, MemberID: "p1", Name: "角色1", Text: "<b>出發</b>"},
	}
	for i, c := range clients {
		got := drain(c)
		if len(got) != 2 || got[0].History || got[0].Messages[0] != want[0] || got[1].Messages[0] != want[1] {
			t.Errorf("成員 %d 收到 %+v", i+1, got)
		}
	}
	if got := drain(outsider); len(got) != 0 {
		t.Errorf("非隊員收到 %+v", got)
	}
	if err := s.Say(outsider, "嗨"); !errors.Is(err, ErrNotInParty) {
		t.Errorf("非隊員發言 = %v", err)
	}
}

func TestSayValidation(t *testing.T) {
	long := strings.Repeat("劍", MaxChatLength)
	tests := []struct {
		name, text, want string
	}{
		{"上限", long, long},
		{"上限不含前後空白", " " + long + " ", long},
		{"超出上限", long + "劍", ""},
		{"組合表情符號", "👨\u200d👩\u200d👧", "👨\u200d👩\u200d👧"},
		{"空字串", "", ""},
		{"只有空白", "  　 ", ""},
		{"只有零寬字元", "\u200b\u200d", ""},
		{"換行", "甲\n乙", ""},
		{"結尾換行", "甲\n", ""},
		{"定位字元", "甲\t乙", ""},
		{"空位元組", "甲\x00", ""},
		{"C1 控制字元", "甲\u0085乙", ""},
		{"行分隔符號", "甲\u2028乙", ""},
		{"雙向覆寫", "甲\u202e乙", ""},
		{"不合法的 UTF-8", "甲\xff", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewService(nil)
			clients, _ := group(t, s, 2, false)
			drain(clients[1])
			err := s.Say(clients[0], tt.text)
			got := drain(clients[1])
			if tt.want == "" {
				if !errors.Is(err, ErrBadChat) || len(got) != 0 {
					t.Errorf("應拒絕：err = %v，轉發 %+v", err, got)
				}
				return
			}
			if err != nil || len(got) != 1 || got[0].Messages[0].Text != tt.want {
				t.Errorf("err = %v，收到 %+v", err, got)
			}
		})
	}
}

func TestChatHistory(t *testing.T) {
	s := NewService(nil)
	clients, code := group(t, s, 2, false)
	leader, member := clients[0], clients[1]
	for i := range chatHistory + 5 {
		must(t, s.Say(leader, fmt.Sprint(i+1)))
		drain(leader)
		drain(member)
	}
	check := func(name string, c *Client, first, last int) {
		t.Helper()
		got := drain(c)
		if len(got) != 1 || !got[0].History || len(got[0].Messages) != chatHistory ||
			got[0].Messages[0].Seq != first || got[0].Messages[chatHistory-1].Seq != last {
			t.Errorf("%s收到 %+v", name, got)
		}
	}

	late := s.Connect(3)
	must(t, s.Join(late, profile("遲到"), code))
	check("新成員", late, 6, 55)

	// 戰鬥中也能聊天；斷線的成員接回後取得期間的訊息。
	for _, c := range []*Client{leader, member, late} {
		must(t, s.SetReady(c, true))
	}
	must(t, depart(s, leader))
	s.Disconnect(member)
	must(t, s.Say(leader, "打起來了"))
	check("接回的成員", s.Connect(2), 7, 56)

	// 尚未發現中斷的舊連線被新連線取代。
	check("新連線", s.Connect(1), 7, 56)
	if err := s.Say(leader, "舊連線"); !errors.Is(err, ErrStale) {
		t.Errorf("舊連線發言 = %v", err)
	}
}

// 跟不上的成員在聊天時被中斷，其他成員照常收到。
func TestSaySlowClient(t *testing.T) {
	s := NewService(nil)
	clients, _ := group(t, s, 3, false)
	leader, other := clients[0], clients[2]
	for range clientBuffer + 1 {
		must(t, s.Say(leader, "嗨"))
		drain(leader)
		drain(other)
	}
	must(t, s.Say(leader, "還在"))
	got := drain(other)
	if len(got) != 1 || got[0].Messages[0].Text != "還在" {
		t.Errorf("收到 %+v", got)
	}
	if s.Joined(clients[1]) {
		t.Error("跟不上的成員應已中斷")
	}
}

// 6 人同時發言，所有人依相同順序收到；資料競爭由 go test -race 檢查。
func TestConcurrentSay(t *testing.T) {
	const rounds = 100
	s := NewService(nil)
	clients, _ := group(t, s, MaxMembers, false)
	for _, c := range clients {
		drain(c)
	}
	received := make([][]ChatMessage, len(clients))
	// 一輪讀完才送下一輪，避免讀取端落後而被中斷。
	for n := range rounds {
		var wg sync.WaitGroup
		for i, c := range clients {
			wg.Go(func() {
				if err := s.Say(c, fmt.Sprintf("%d-%d", i, n)); err != nil {
					t.Error(err)
				}
			})
			wg.Go(func() {
				for range clients {
					received[i] = append(received[i], (<-c.States()).Chat.Messages...)
				}
			})
		}
		wg.Wait()
	}
	for i, got := range received {
		if len(got) != rounds*MaxMembers {
			t.Fatalf("成員 %d 收到 %d 則", i+1, len(got))
		}
		for j, m := range got {
			if m.Seq != j+1 || m != received[0][j] {
				t.Fatalf("成員 %d 第 %d 則 = %+v", i+1, j+1, m)
			}
		}
	}
}
