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
	typePartyMode     = "party.mode"
	typePartyKick     = "party.kick"
	typePartyTransfer = "party.transfer"
	typePartyFloor    = "party.floor"
	typePartyDepart   = "party.depart"
	typePartyList     = "party.list" // 回應使用同一個種類

	typeChatSend = "chat.send"

	typeFriendInvite = "friend.invite" // 邀請好友加入自己的隊伍

	typeRunMode     = "run.mode"     // 整備點改自己的戰鬥模式
	typeRunContinue = "run.continue" // 隊長讓全隊繼續下一關
	typeRunReturn   = "run.return"   // 隊長讓全隊回城
	typeRunAdvance  = "run.advance"  // 隊長讓全隊連續推進
	typeRunRetreat  = "run.retreat"  // 隊長在戰鬥中讓全隊撤退
	typeRunPotion   = "run.potion"   // 整備點對自己喝回復藥水
	typeRunEquip    = "run.equip"    // 整備點更換自己的主手武器或副手
	typeRunRefill   = "run.refill"   // 設定自己的自動補給門檻，任何時候都可送
)

// 伺服器主動送出的訊息種類。
const (
	typeError        = "error" // 回報錯誤
	typePartyState   = "party.state"
	typeChatMessages = "chat.messages"

	typeFriendInvited    = "friend.invited"    // 邀請已送達
	typeFriendInvitation = "friend.invitation" // 收到好友的組隊邀請
	typeFriendChanged    = "friend.changed"    // 好友清單有變動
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
	codeFloorLocked      = "floor_locked" // 起始關尚未解鎖
	codeNotLeader        = "not_leader"
	codeNotResting       = "not_resting"  // 不在整備點
	codeTooSoon          = "too_soon"     // 整備點停留時間不夠
	codeTopFloor         = "top_floor"    // 已到本層最後一關，只能回城
	codeNotFighting      = "not_fighting" // 不在戰鬥中，不能撤退
	codeNoAttacker       = "no_attacker"
	codeFullHP           = "full_hp"        // HP 已滿，不需喝藥
	codeNoPotion         = "no_potion"      // 沒有回復藥水
	codePotionChanged    = "potion_changed" // 指令依據的藥水數量已過時
	codeEquipRejected    = "equip_rejected" // 整備點換裝被拒絕，訊息說明原因
	codeNotFriends       = "not_friends"
	codeEventClosed      = "event_closed"
	codeFriendBusy       = "friend_busy" // 好友組隊中或爬塔中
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
	Style string `json:"style"`           // 省略時使用混合風格
	Event bool   `json:"event,omitempty"` // 挑戰限時活動魔王
	Floor int    `json:"floor,omitempty"` // 單人的起始關（全塔序號），省略時從第 1 關；需已解鎖
}

type reportStyle struct {
	Style string `json:"style"`
}

type partyCreate struct {
	Public      bool   `json:"public"`      // 是否列在公開隊伍列表
	Name        string `json:"name"`        // 隊伍名稱，留空用預設
	Description string `json:"description"` // 隊伍簡介
}

type partyJoin struct {
	Code string `json:"code"`
}

type partyList struct {
	Floor int `json:"floor"` // 省略或 0 時不篩選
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

type friendInvite struct {
	Name string `json:"name"` // 好友的角色名稱
}

type friendInvited struct {
	Name    string `json:"name"`              // 好友的角色名稱
	Created bool   `json:"created,omitempty"` // 這次邀請同時建立了隊伍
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

type runPotion struct {
	// Have 是送出時看到的剩餘藥水數量，用來擋掉重送。
	Have int `json:"have"`
}

type runEquip struct {
	// EquipmentID 是背包裡要換上的裝備；Slot 是 main_hand 或 off_hand。
	EquipmentID int64  `json:"equipment_id"`
	Slot        string `json:"slot"`
}

type runRefill struct {
	Percent *int `json:"percent"` // 0 是關閉
}
