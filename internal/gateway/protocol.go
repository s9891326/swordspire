package gateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// 客戶端可送的訊息種類。
const (
	typeBattleStart = "battle.start"
	typeReportStyle = "report.style"
)

// typeError 是伺服器回報錯誤的訊息種類。
const typeError = "error"

// 錯誤碼。
const (
	codeBadMessage       = "bad_message"  // 不是合法的訊息格式
	codeUnknownType      = "unknown_type" // 未知的訊息種類
	codeInvalidData      = "invalid_data" // data 欄位不合法
	codeRateLimited      = "rate_limited"
	codeBattleInProgress = "battle_in_progress"
	codeNoBattle         = "no_battle"
	codeNoCharacter      = "no_character"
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
