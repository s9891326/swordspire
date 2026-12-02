package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/party"
)

// 客戶端可送的訊息種類。
const (
	typeBattleStart = "battle.start"
	typeReportStyle = "report.style"

	typePartyCreate   = "party.create"
	typePartyJoin     = "party.join"
	typePartyLeave    = "party.leave"
	typePartyReady    = "party.ready"
	typePartyMode     = "party.mode"
	typePartyKick     = "party.kick"
	typePartyTransfer = "party.transfer"
	typePartyFloor    = "party.floor"
	typePartyDepart   = "party.depart"
	typePartyList     = "party.list" // 回應使用同一個種類

	typeChatSend = "chat.send"

	typeRunMode     = "run.mode"     // 整備點改自己的戰鬥模式
	typeRunContinue = "run.continue" // 隊長讓全隊繼續上一層
	typeRunReturn   = "run.return"   // 隊長讓全隊回城
)

// 伺服器主動送出的訊息種類。
const (
	typeError        = "error" // 回報錯誤
	typePartyState   = "party.state"
	typeChatMessages = "chat.messages"
)

// 錯誤碼。
const (
	codeBadMessage       = "bad_message"  // 不是合法的訊息格式
	codeUnknownType      = "unknown_type" // 未知的訊息種類
	codeInvalidData      = "invalid_data" // data 欄位不合法
	codeRateLimited      = "rate_limited"
	codeBattleInProgress = "battle_in_progress"
	codeNoBattle         = "no_battle"
	codeNoCharacter      = "no_character"
	codeInParty          = "in_party"
	codeNotLeader        = "not_leader"
	codeNotResting       = "not_resting" // 不在整備點
	codeTooSoon          = "too_soon"    // 整備點停留時間不夠
	codeTopFloor         = "top_floor"   // 已到目前開放的最高層，只能回城
	codeNoAttacker       = "no_attacker"
	codeInternal         = "internal"
)

// request 是客戶端訊息的外層。seq 由客戶端遞增，錯誤回應會附上。
type request struct {
	Type string          `json:"type"`
	Seq  int64           `json:"seq"`
	Data json.RawMessage `json:"data"`
}

// response 是伺服器訊息的外層；seq 只用於 error。
type response struct {
	Type string `json:"type"`
	Seq  int64  `json:"seq,omitempty"`
	Data any    `json:"data"`
}

type errorData struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// battleStart 只帶玩家的意圖；角色、怪物、數值與亂數由伺服器決定。
type battleStart struct {
	Style string `json:"style"` // 省略時使用混合風格
}

type reportStyle struct {
	Style string `json:"style"`
}

type partyCreate struct {
	Public bool `json:"public"` // 是否列在公開隊伍列表
}

type partyJoin struct {
	Code string `json:"code"`
}

type partyList struct {
	Floor int `json:"floor"` // 省略或 0 時不篩選
}

type partyReady struct {
	Ready *bool  `json:"ready"`
	Style string `json:"style"` // 出發後使用的戰報風格，省略時沿用目前的
}

type partyMode struct {
	Mode combat.Mode `json:"mode"`
}

type partyTarget struct {
	MemberID string `json:"member_id"`
}

type partyFloor struct {
	Floor int `json:"floor"`
}

type chatSend struct {
	Text string `json:"text"`
}

type partyListData struct {
	Floor   int             `json:"floor"`
	Parties []party.Summary `json:"parties"`
}

// decodeStrict 解析單一 JSON 物件，拒絕未知欄位與多餘內容。
func decodeStrict(data []byte, v any) error {
	if trimmed := bytes.TrimSpace(data); len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("必須是 JSON 物件")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("物件之後還有多餘內容")
	}
	return nil
}

type runMode struct {
	Mode combat.Mode `json:"mode"`
}
