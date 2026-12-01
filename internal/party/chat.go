package party

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// MaxChatLength 是一則聊天訊息的字數上限，以 Unicode 碼位計，不含前後空白。
	MaxChatLength = 200
	// chatHistory 是每支隊伍保留、供新加入與接回的成員取得的訊息數。
	chatHistory = 50
)

// ErrBadChat 表示聊天內容是空的、太長或含控制字元。
var ErrBadChat = errors.New("聊天訊息需為 1～200 字，且不可含換行或其他控制字元")

// Chat 是送給一位成員的聊天訊息。
type Chat struct {
	// History 為 true 時是隊伍的近期訊息，取代成員手上的內容；否則是新訊息。
	History bool `json:"history"`
	// Messages 由舊到新排列。
	Messages []ChatMessage `json:"messages"`
}

// ChatMessage 是一則聊天訊息。內容是未經跳脫的純文字，顯示端不得當作標記解析。
type ChatMessage struct {
	Seq      int    `json:"seq"`       // 隊伍內由 1 遞增
	MemberID string `json:"member_id"` // 發言成員
	Name     string `json:"name"`
	Text     string `json:"text"`
}

// Say 把一則聊天訊息送給隊伍的所有在線成員（含自己）。城鎮與戰鬥中都能使用。
func (s *Service) Say(c *Client, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, m, err := s.find(c)
	if err != nil {
		return err
	}
	text, err = cleanChat(text)
	if err != nil {
		return err
	}
	t.said++
	line := ChatMessage{Seq: t.said, MemberID: m.id, Name: m.profile.Name, Text: text}
	t.chat = append(t.chat, line)
	if len(t.chat) > chatHistory {
		t.chat = slices.Delete(t.chat, 0, len(t.chat)-chatHistory)
	}
	// 傳送失敗會改動成員，先複製名單；因此中斷的成員由 closed 排除。
	for _, other := range slices.Clone(t.members) {
		if !other.offline && !other.client.closed {
			s.send(other.client, State{Chat: &Chat{Messages: []ChatMessage{line}}})
		}
	}
	return nil
}

// sendHistory 把隊伍的近期訊息送給剛加入或接回的 c。需持有 s.mu。
func (s *Service) sendHistory(t *team, c *Client) {
	// 先前的廣播可能已讓跟不上的 c 中斷。
	if len(t.chat) == 0 || c.closed || s.joined[c.account] != t {
		return
	}
	s.send(c, State{Chat: &Chat{History: true, Messages: slices.Clone(t.chat)}})
}

// cleanChat 檢查內容並去除前後空白。
func cleanChat(text string) (string, error) {
	if !utf8.ValidString(text) || strings.ContainsFunc(text, forbidden) {
		return "", ErrBadChat
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > MaxChatLength || !strings.ContainsFunc(text, visible) {
		return "", ErrBadChat
	}
	return text, nil
}

// forbidden 是控制字元、換行分隔符號，以及能改變周圍文字顯示順序的雙向控制字元。
func forbidden(r rune) bool {
	return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || unicode.Is(unicode.Bidi_Control, r)
}

func visible(r rune) bool {
	return unicode.IsGraphic(r) && !unicode.IsSpace(r)
}
