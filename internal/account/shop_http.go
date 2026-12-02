package account

import (
	"net/http"

	"github.com/s9891326/swordspire/internal/content"
)

type tradeRequest struct {
	RequestID   string `json:"request_id"`
	ItemID      string `json:"item_id"`
	Quantity    int    `json:"quantity"`
	EquipmentID int64  `json:"equipment_id"` // 賣出裝備時使用，與 item_id 擇一
}

type shopItemBody struct {
	namedBody
	Kind  content.ItemKind  `json:"kind"`
	Slot  content.EquipSlot `json:"slot,omitempty"` // 裝備部位
	Price int               `json:"price"`
}

type shopBody struct {
	Items []shopItemBody `json:"items"`
}

func (a *api) shop(w http.ResponseWriter, r *http.Request) {
	if _, err := a.service.Authenticate(r.Context(), Token(r)); err != nil {
		writeFailure(w, err)
		return
	}
	out := shopBody{Items: []shopItemBody{}}
	for _, e := range a.opts.Characters.Shop() {
		body := shopItemBody{namedBody: namedBody{ID: e.Item.ID, Name: e.Item.Name}, Kind: e.Item.Kind, Price: e.Price}
		if e.Item.Equipment != nil {
			body.Slot = e.Item.Equipment.Slot
		}
		out.Items = append(out.Items, body)
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *api) buy(w http.ResponseWriter, r *http.Request) {
	a.trade(w, r, func(in tradeRequest, accountID int64) (Sheet, error) {
		if in.EquipmentID != 0 {
			return Sheet{}, &InputError{Message: "購買不需要 equipment_id"}
		}
		return a.opts.Characters.Buy(r.Context(), accountID, in.RequestID, in.ItemID, in.Quantity)
	})
}

func (a *api) sell(w http.ResponseWriter, r *http.Request) {
	a.trade(w, r, func(in tradeRequest, accountID int64) (Sheet, error) {
		switch {
		case (in.ItemID == "") == (in.EquipmentID == 0):
			return Sheet{}, &InputError{Message: "賣出需指定 item_id 或 equipment_id 其中之一"}
		case in.EquipmentID != 0:
			if in.Quantity != 0 && in.Quantity != 1 {
				return Sheet{}, &InputError{Message: "裝備一次只能賣一件"}
			}
			return a.opts.Characters.SellEquipment(r.Context(), accountID, in.RequestID, in.EquipmentID)
		}
		return a.opts.Characters.SellItem(r.Context(), accountID, in.RequestID, in.ItemID, in.Quantity)
	})
}

// trade 驗證登入、讀取買賣請求，執行後回傳更新後的角色。
func (a *api) trade(w http.ResponseWriter, r *http.Request, run func(in tradeRequest, accountID int64) (Sheet, error)) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in tradeRequest
	if !readJSON(w, r, &in, "內容必須是含 request_id、item_id 與 quantity 的 JSON 物件") {
		return
	}
	sheet, err := run(in, identity.Account.ID)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

// repair 修理裝備；equipment_id 省略（0）代表修理全部有損耗的裝備。
func (a *api) repair(w http.ResponseWriter, r *http.Request) {
	a.trade(w, r, func(in tradeRequest, accountID int64) (Sheet, error) {
		return a.opts.Characters.Repair(r.Context(), accountID, in.RequestID, in.EquipmentID)
	})
}

// dismantle 分解背包裡的一件裝備。
func (a *api) dismantle(w http.ResponseWriter, r *http.Request) {
	a.trade(w, r, func(in tradeRequest, accountID int64) (Sheet, error) {
		return a.opts.Characters.Dismantle(r.Context(), accountID, in.RequestID, in.EquipmentID)
	})
}
