package account

import (
	"cmp"
	"maps"
	"net/http"
	"slices"

	"github.com/s9891326/swordspire/internal/content"
)

type newCharacter struct {
	Name   string `json:"name"`
	Weapon string `json:"weapon"`
}

type allocation struct {
	Strength int `json:"strength"`
	Agility  int `json:"agility"`
	Vitality int `json:"vitality"`
	Spirit   int `json:"spirit"`
	Luck     int `json:"luck"`
}

// lockRequest 鎖定或解鎖一件裝備（equipment_id）或一種道具（item_id），兩者擇一。
type lockRequest struct {
	EquipmentID int64  `json:"equipment_id"`
	ItemID      string `json:"item_id"`
	Locked      *bool  `json:"locked"`
}

type equipRequest struct {
	EquipmentID int64 `json:"equipment_id"`
	Slot        Slot  `json:"slot"` // 空字串代表卸下
}

type equipmentBody struct {
	ID           int64             `json:"id"`
	Item         namedBody         `json:"item"`
	Kind         content.EquipSlot `json:"kind"` // 裝備部位
	Slot         Slot              `json:"slot"` // 空字串代表在背包
	Attack       int               `json:"attack"`
	Defense      int               `json:"defense"`
	Strength     int               `json:"strength"`
	Agility      int               `json:"agility"`
	Quality      int               `json:"quality"` // 品質百分比，標準為 100
	Enhance      int               `json:"enhance"`
	EnhanceSteps []string          `json:"enhance_steps"` // 依序每一級選的強化方向 ID
	Forged       *forgedBody       `json:"forged,omitempty"`
	Maker        string            `json:"maker,omitempty"` // 製作者署名，不是製作出來的裝備沒有
	SellPrice    int               `json:"sell_price"`      // 商店收購價，0 代表不收購
	Locked       bool              `json:"locked"`          // 已鎖定：不能賣出或分解
	Rarity       content.Rarity    `json:"rarity"`
	Effects      []string          `json:"effects"` // 飾品特效說明，沒有特效時為空
	Salvage      []stackBody       `json:"salvage"` // 分解可拆回的素材，空代表不能分解
	// CanSalvage 為 true 代表可以分解；耐久低的武器可能拆不出任何素材（Salvage 為空）。
	CanSalvage bool `json:"can_salvage"`
	// Durability 只有主手武器有（CRF-10）；分解與收購價已依目前耐久折算。
	Durability *durabilityBody `json:"durability,omitempty"`
}

// durabilityBody 是武器的耐久；Low 表示低於警告門檻。
type durabilityBody struct {
	Current int  `json:"current"`
	Max     int  `json:"max"`
	Low     bool `json:"low"`
}

// forgedBody 是命名鑄劍的名字與各屬性百分比。
type forgedBody struct {
	Name        string `json:"name"`
	AttackPct   int    `json:"attack_pct"`
	StrengthPct int    `json:"strength_pct"`
	AgilityPct  int    `json:"agility_pct"`
}

type characterBody struct {
	Name          string          `json:"name"`
	Title         string          `json:"title"` // 掛上的稱號文字，空字串代表沒有
	Weapon        namedBody       `json:"weapon"`
	Level         int             `json:"level"`
	Exp           int             `json:"exp"`
	ExpNext       int             `json:"exp_next"` // 0 代表已滿級
	UnspentPoints int             `json:"unspent_points"`
	HP            int             `json:"hp"`
	SP            int             `json:"sp"`
	Attack        int             `json:"attack"`
	Defense       int             `json:"defense"`
	Strength      int             `json:"strength"`
	Agility       int             `json:"agility"`
	Vitality      int             `json:"vitality"`
	Spirit        int             `json:"spirit"`
	Luck          int             `json:"luck"`
	Coins         int             `json:"coins"`
	Items         []itemBody      `json:"items"`
	Equipment     []equipmentBody `json:"equipment"`
	Proficiency   int             `json:"proficiency"` // 目前武器的熟練度
	// Unarmed 為 true 代表主手空著（武器碎裂後），以拳頭出戰，沒有劍技。
	Unarmed    bool        `json:"unarmed"`
	Forging    int         `json:"forging"`     // 鍛造熟練度
	Skills     []skillBody `json:"skills"`      // 目前武器的所有劍技
	SkillSlots int         `json:"skill_slots"` // 劍技欄位數
	// AttributeHelp 是各能力值的效果說明。
	AttributeHelp attributeHelpBody `json:"attribute_help"`
	// Derived 是由能力值與武器換算出的暴擊率、功速、招架與閃避等數值。
	Derived []derivedBody `json:"derived"`
	// StartFloors 是可選的起始關（全塔序號，遞增），第 1 關一定有。
	StartFloors []int `json:"start_floors"`
	// BasicAttack 是目前武器普通攻擊的說明，供與劍技比較。
	BasicAttack moveBody `json:"basic_attack"`
	// Proficiencies 是各武器的熟練度，包含沒有練過的武器。
	Proficiencies []proficiencyBody `json:"proficiencies"`
	Record        Record            `json:"record"`
	// NewLayerStage 是剛開放、還沒通過任何一關的新層第 1 關（全塔序號）；0 代表沒有。
	NewLayerStage int `json:"new_layer_stage"`
}

type proficiencyBody struct {
	Weapon namedBody `json:"weapon"`
	Points int       `json:"points"`
}

type loadoutRequest struct {
	Skills []string `json:"skills"`
}

type namedBody struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type itemBody struct {
	namedBody
	Description string           `json:"description,omitempty"`
	Kind        content.ItemKind `json:"kind"`
	Quantity    int              `json:"quantity"`
	SellPrice   int              `json:"sell_price"`      // 商店收購價，0 代表不收購
	Locked      bool             `json:"locked"`          // 已鎖定：不能賣出，也不會被製作與強化消耗
	Stats       []string         `json:"stats,omitempty"` // 屬性說明
}

type skillBody struct {
	namedBody
	UnlockAt int      `json:"unlock_at"`
	Unlocked bool     `json:"unlocked"`
	Equipped bool     `json:"equipped"` // 已放進劍技欄
	Info     moveBody `json:"info"`     // 招式說明，未解鎖的也附上
}

type movesBody struct {
	Moves []moveBody `json:"moves"`
}

// moves 回傳戰報招式名稱的說明卡內容。
func (a *api) moves(w http.ResponseWriter, r *http.Request) {
	if _, err := a.service.Authenticate(r.Context(), Token(r)); err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, movesBody{Moves: moveCatalog(a.opts.Characters.content)})
}

func (a *api) character(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	sheet, err := a.opts.Characters.Get(r.Context(), identity.Account.ID)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

func (a *api) createCharacter(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in newCharacter
	if !readJSON(w, r, &in, "內容必須是含 name 與 weapon 的 JSON 物件") {
		return
	}
	sheet, err := a.opts.Characters.Create(r.Context(), identity.Account.ID, in.Name, in.Weapon)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, a.opts.Characters.body(sheet))
}

func (a *api) allocate(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in allocation
	if !readJSON(w, r, &in, "內容必須是含整數 strength、agility、vitality、spirit 或 luck 的 JSON 物件") {
		return
	}
	sheet, err := a.opts.Characters.Allocate(r.Context(), identity.Account.ID, Points(in))
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

func (a *api) equip(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in equipRequest
	if !readJSON(w, r, &in, "內容必須是含整數 equipment_id 與 slot 的 JSON 物件") {
		return
	}
	sheet, err := a.opts.Characters.Equip(r.Context(), identity.Account.ID, in.EquipmentID, in.Slot)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

func (a *api) lock(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in lockRequest
	if !readJSON(w, r, &in, "內容必須是含 locked 與 equipment_id 或 item_id 的 JSON 物件") {
		return
	}
	if in.Locked == nil || (in.EquipmentID == 0) == (in.ItemID == "") {
		writeFailure(w, &InputError{Message: "需要 locked，以及 equipment_id 或 item_id 擇一"})
		return
	}
	var sheet Sheet
	if in.ItemID != "" {
		sheet, err = a.opts.Characters.SetItemLock(r.Context(), identity.Account.ID, in.ItemID, *in.Locked)
	} else {
		sheet, err = a.opts.Characters.SetEquipmentLock(r.Context(), identity.Account.ID, in.EquipmentID, *in.Locked)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

func (a *api) loadout(w http.ResponseWriter, r *http.Request) {
	identity, err := a.service.Authenticate(r.Context(), Token(r))
	if err != nil {
		writeFailure(w, err)
		return
	}
	var in loadoutRequest
	if !readJSON(w, r, &in, "內容必須是含字串陣列 skills 的 JSON 物件") {
		return
	}
	if in.Skills == nil {
		writeFailure(w, &InputError{Message: "缺少 skills"})
		return
	}
	sheet, err := a.opts.Characters.SetLoadout(r.Context(), identity.Account.ID, in.Skills)
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a.opts.Characters.body(sheet))
}

// body 把角色轉成回應內容，附上顯示用的名稱。
func (s *Characters) body(sheet Sheet) characterBody {
	weapon := s.content.Weapons[sheet.WeaponID]
	fighting := weapon // 普通攻擊與防禦說明用實際出戰的武器；主手空著時是拳頭
	if sheet.Unarmed && s.content.Rules.Fist != nil {
		fighting = *s.content.Rules.Fist
	}
	out := characterBody{
		Name:   sheet.Name,
		Title:  s.content.Title(sheet.Title),
		Weapon: namedBody{ID: weapon.ID, Name: weapon.Name},
		Level:  sheet.Level, Exp: sheet.Exp, ExpNext: sheet.ExpNext, UnspentPoints: sheet.UnspentPoints,
		HP: sheet.Stats.HP, SP: sheet.Stats.SP, Attack: sheet.Stats.Attack, Defense: sheet.Stats.Defense,
		Strength: sheet.Stats.Strength, Agility: sheet.Stats.Agility,
		Vitality: sheet.Stats.Vitality, Spirit: sheet.Stats.Spirit, Luck: sheet.Stats.Luck,
		Coins:       sheet.Coins,
		Items:       []itemBody{},
		Proficiency: sheet.Proficiency[sheet.WeaponID], Forging: sheet.Forging,
		Skills:     []skillBody{},
		Equipment:  []equipmentBody{},
		SkillSlots: s.content.Character.SkillSlots, Record: sheet.Record, Unarmed: sheet.Unarmed,
		AttributeHelp: attributeHelp(s.content.Rules),
		StartFloors:   s.content.Rules.Tower.StartStages(sheet.UnlockedStages),
		Derived:       derivedStats(s.content.Rules, fighting, sheet.Stats.Strength, sheet.Stats.Agility, sheet.Stats.Spirit, sheet.Stats.Luck),
		BasicAttack:   basicHelp(s.content, fighting),
	}
	tower := s.content.Rules.Tower
	if layer := tower.OpenLayers(sheet.UnlockedStages); layer > 1 && sheet.Record.HighestFloor < tower.At(layer, 1) {
		out.NewLayerStage = tower.At(layer, 1)
	}
	for _, id := range slices.Sorted(maps.Keys(s.content.Weapons)) {
		out.Proficiencies = append(out.Proficiencies, proficiencyBody{
			Weapon: namedBody{ID: id, Name: s.content.Weapons[id].Name}, Points: sheet.Proficiency[id],
		})
	}
	for _, e := range sheet.Equipment {
		item := s.content.Items[e.ItemID]
		body := equipmentBody{
			ID: e.ID, Item: namedBody{ID: e.ItemID, Name: e.ItemID}, Slot: e.Slot,
			Attack: e.Attack, Defense: e.Defense, Strength: e.Strength, Agility: e.Agility,
			Quality: cmp.Or(e.Quality, 100), Enhance: e.Enhance, EnhanceSteps: append([]string{}, e.EnhanceSteps...),
			SellPrice: e.worn(item.SellPrice), Maker: e.Maker, Locked: e.Locked, Rarity: item.Rarity, Effects: []string{}, Salvage: []stackBody{},
		}
		if e.MaxDurability > 0 {
			body.Durability = &durabilityBody{Current: e.Durability, Max: e.MaxDurability, Low: e.DurabilityLow(s.content.Rules.Durability)}
		}
		if e.Name != "" {
			body.Forged = &forgedBody{Name: e.Name, AttackPct: e.AttackPct, StrengthPct: e.StrengthPct, AgilityPct: e.AgilityPct}
		}
		if body.Rarity == "" {
			body.Rarity = content.RarityCommon // 內容移除後仍顯示持有的裝備
		}
		if item.Equipment != nil {
			body.Item.Name, body.Kind = item.Name, item.Equipment.Slot
			body.Effects = append(body.Effects, item.Equipment.Effects.Describe()...)
			back, can := s.SalvageOf(e)
			body.CanSalvage = can
			for _, m := range back {
				body.Salvage = append(body.Salvage, stackBody{Item: namedBody{ID: m.ItemID, Name: s.content.Items[m.ItemID].Name}, Quantity: m.Quantity})
			}
		}
		out.Equipment = append(out.Equipment, body)
	}
	for _, id := range slices.Sorted(maps.Keys(sheet.Items)) {
		name, kind := id, content.KindMaterial // 內容移除後仍顯示持有的道具
		if item, ok := s.content.Items[id]; ok {
			name, kind = item.Name, item.Kind
		}
		out.Items = append(out.Items, itemBody{namedBody: namedBody{ID: id, Name: name}, Description: s.content.Items[id].Description, Kind: kind, Quantity: sheet.Items[id], SellPrice: s.content.Items[id].SellPrice, Locked: slices.Contains(sheet.LockedItems, id), Stats: s.itemStats(id)})
	}
	for i, id := range weapon.SkillIDs {
		out.Skills = append(out.Skills, skillBody{
			namedBody: namedBody{ID: id, Name: s.content.Skills[id].Name},
			UnlockAt:  weapon.UnlockAt[i],
			Unlocked:  sheet.Proficiency[sheet.WeaponID] >= weapon.UnlockAt[i],
			Equipped:  slices.Contains(sheet.SkillIDs, id),
			Info:      skillHelp(s.content, s.content.Skills[id]),
		})
	}
	return out
}

// itemStats 回傳道具的屬性說明；主手與副手裝備另註明搭配的武器。
func (s *Characters) itemStats(id string) []string {
	item := s.content.Items[id]
	out := item.Describe()
	if e := item.Equipment; e != nil && e.WeaponID != "" {
		out = append([]string{"適用" + s.content.Weapons[e.WeaponID].Name}, out...)
	}
	return out
}

type stackBody struct {
	Item     namedBody `json:"item"`
	Quantity int       `json:"quantity"`
}
