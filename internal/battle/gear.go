package battle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

// HeroWeapon 是角色主手武器的耐久與它提供的能力值（CRF-10）。
// Hero.WeaponID 非空而 Weapon 為 nil 時，這把武器沒有耐久（測試或沒有耐久機制的角色）。
type HeroWeapon struct {
	EquipmentID   int64 // 結算時用來找到這把武器
	Name          string
	Durability    int
	MaxDurability int
	// 以下是這把武器本身提供的能力值，碎裂時從角色總值中移除。
	Attack   int
	Strength int
	Agility  int
	Defense  int
}

// Spare 是背包裡可以在整備點換上的主手武器或副手（WLD-15）。
type Spare struct {
	EquipmentID   int64  `json:"equipment_id"`
	Name          string `json:"name"`
	Slot          string `json:"slot"`   // main_hand 或 off_hand
	Weapon        string `json:"weapon"` // 武器種類名稱
	Attack        int    `json:"attack"`
	Defense       int    `json:"defense"`
	Durability    int    `json:"durability"`     // 副手沒有耐久，為 0
	MaxDurability int    `json:"max_durability"` // 副手沒有耐久，為 0
}

// WeaponView 是主手武器的顯示內容。
type WeaponView struct {
	Name string `json:"name"`
	// Kind 是武器種類（例如細劍、雙手斧）；徒手時省略。
	Kind          string `json:"kind,omitempty"`
	Durability    int    `json:"durability"`
	MaxDurability int    `json:"max_durability"`
	// Low 表示耐久低於警告門檻。
	Low bool `json:"low"`
	// Broken 表示武器已碎裂，目前徒手戰鬥；此時 Name 是拳頭。
	Broken bool `json:"broken,omitempty"`
}

// GearView 是整備點顯示的裝備：目前的主手與副手，以及背包裡可換的武器。
type GearView struct {
	Weapon  WeaponView `json:"weapon"`
	OffHand string     `json:"off_hand,omitempty"`
	Spares  []Spare    `json:"spares"`
}

// EquipError 表示整備點更換裝備被拒絕，Message 可直接顯示給玩家。
type EquipError struct{ Message string }

func (e *EquipError) Error() string { return e.Message }

// ErrNoEquip 表示這位角色沒有可更換裝備的設定（Hero.Equip 為 nil）。
var ErrNoEquip = errors.New("這位角色不能在整備點更換裝備")

// heroIndex 回傳角色在 players 中的位置，沒有時為 -1。
func (r *Room) heroIndex(id string) int { return slices.Index(r.players, id) }

// weaponView 回傳角色目前武器的顯示內容；沒有耐久資料時為 nil。
func (r *Room) weaponView(id string) *WeaponView {
	i := r.heroIndex(id)
	if i < 0 {
		return nil
	}
	h := r.heroes[i]
	if h.WeaponID == "" {
		return r.fistView()
	}
	if h.Weapon == nil {
		return nil
	}
	w := *h.Weapon
	d := r.dur[id]
	if r.phase == PhaseFight && r.battle != nil { // 戰鬥中看引擎的即時耐久
		var broken bool
		if d, broken = r.battle.Durability(id); broken {
			return r.fistView()
		}
	}
	return &WeaponView{Name: w.Name, Kind: r.content.Weapons[h.WeaponID].Name, Durability: d, MaxDurability: w.MaxDurability, Low: r.content.Rules.Durability.Warn(d, w.MaxDurability)}
}

// fistView 是徒手戰鬥時的武器顯示。
func (r *Room) fistView() *WeaponView {
	name := "拳頭"
	if f := r.content.Rules.Fist; f != nil && f.Name != "" {
		name = f.Name
	}
	return &WeaponView{Name: name, Broken: true}
}

// gearView 回傳角色在整備點看到的裝備；沒有裝備資料時為 nil。
func (r *Room) gearView(id string) *GearView {
	i := r.heroIndex(id)
	if i < 0 {
		return nil
	}
	h := r.heroes[i]
	if h.Equip == nil && h.Weapon == nil && h.WeaponID != "" && len(h.Spares) == 0 {
		return nil
	}
	view := &GearView{OffHand: h.OffHand, Spares: slices.Clone(h.Spares)}
	if view.Spares == nil {
		view.Spares = []Spare{}
	}
	if w := r.weaponView(id); w != nil {
		view.Weapon = *w
	}
	return view
}

// build 依角色設定建立進場的參戰者與它在戰報中的名稱資料。
func (r *Room) build(h Hero, id string) (combat.Fighter, content.Weapon, error) {
	c := r.content
	var weapon content.Weapon
	if h.WeaponID == "" {
		if c.Rules.Fist == nil {
			return combat.Fighter{}, weapon, fmt.Errorf("%w：沒有設定拳頭", ErrUnknownWeapon)
		}
		weapon = *c.Rules.Fist
	} else {
		var ok bool
		if weapon, ok = c.Weapons[h.WeaponID]; !ok {
			return combat.Fighter{}, weapon, fmt.Errorf("%w：%q", ErrUnknownWeapon, h.WeaponID)
		}
		weapon.SkillIDs = h.SkillIDs
	}
	mode := h.Mode
	if mode == "" {
		mode = combat.ModeAttack
	}
	base := combat.Fighter{
		ID: id, Team: playerTeam,
		MaxHP: h.HP, MaxSP: h.SP,
		Attack: h.Attack, Strength: h.Strength, Defense: h.Defense,
	}
	player, err := r.equip(base, weapon, h, mode, h.Agility)
	if err != nil {
		return combat.Fighter{}, weapon, err
	}
	if h.WeaponID != "" && h.Weapon != nil && c.Rules.Fist != nil {
		// 同一位角色拿掉武器後的能力：碎裂時引擎改用這組數值。
		w := *h.Weapon
		bare := base
		bare.Attack, bare.Strength, bare.Defense = max(0, h.Attack-w.Attack), max(0, h.Strength-w.Strength), max(0, h.Defense-w.Defense)
		fists, err := r.equip(bare, *c.Rules.Fist, h, mode, max(0, h.Agility-w.Agility))
		if err != nil {
			return combat.Fighter{}, weapon, err
		}
		player.Gear = &combat.Gear{Durability: max(1, w.Durability), Unarmed: combat.Unarmed{
			Attack: fists.Attack, Strength: fists.Strength, Defense: fists.Defense,
			CriticalBonus: fists.CriticalBonus, BreakBonus: fists.BreakBonus, BasicAttack: fists.BasicAttack,
			Agility: fists.Auto.Agility, ParryChance: fists.Auto.ParryChance,
			DodgeChance: fists.Auto.DodgeChance, BlockChance: fists.Auto.BlockChance,
		}}
	}
	return player, weapon, nil
}

// equip 依武器補上普通攻擊、劍技、防禦與屬性效果。
func (r *Room) equip(base combat.Fighter, weapon content.Weapon, h Hero, mode combat.Mode, agility int) (combat.Fighter, error) {
	c := r.content
	f, err := combat.CharacterFromContent(base, weapon, c.Skills, c.Rules, mode, agility)
	if err != nil {
		return combat.Fighter{}, fmt.Errorf("建立戰鬥房間: %w", err)
	}
	applyEffects(&f, h.Effects)
	combat.ApplyExtraAttributes(&f, c.Rules.Attributes, h.Spirit, h.Luck)
	return f, nil
}

// Equip 讓角色在整備點更換自己的主手武器或副手（WLD-15），來源是背包裡的裝備，下一關起生效。
// 指令以裝備編號指定，重送時裝備已穿上，結果相同。slot 是 main_hand 或 off_hand。
// 不在整備點回傳 ErrNotResting；被拒絕的原因以 *EquipError 回傳。
func (r *Room) Equip(ctx context.Context, player string, equipmentID int64, slot string) error {
	var err error
	if callErr := r.call(ctx, func() {
		i := r.heroIndex(player)
		switch {
		case i < 0:
			err = ErrNoPlayer
		case r.phase != PhaseRest:
			err = ErrNotResting
		case r.heroes[i].Equip == nil:
			err = ErrNoEquip
		default:
			err = r.swap(ctx, i, equipmentID, slot)
		}
	}); callErr != nil {
		return callErr
	}
	return err
}

// swap 換裝並重建這位角色下一關的設定。
func (r *Room) swap(ctx context.Context, i int, equipmentID int64, slot string) error {
	id := r.players[i]
	old := r.heroes[i]
	next, err := old.Equip(ctx, equipmentID, slot)
	if err != nil {
		return err
	}
	// 只取代與裝備有關的欄位；出發時選的模式、補給與道具維持不變。
	h := old
	h.WeaponID, h.SkillIDs, h.Weapon, h.OffHand, h.Spares = next.WeaponID, next.SkillIDs, next.Weapon, next.OffHand, next.Spares
	h.Attack, h.Strength, h.Agility, h.Defense = next.Attack, next.Strength, next.Agility, next.Defense
	player, weapon, err := r.build(h, id)
	if err != nil {
		return err
	}
	r.heroes[i], r.base[i] = h, player
	r.dur[id] = 0
	if h.Weapon != nil {
		r.dur[id] = h.Weapon.Durability
	}
	r.actors[id] = r.actor(h, player, weapon)
	// 目前的 HP、SP 不回滿，超過新上限時降到上限。
	if v, ok := r.carry[id]; ok {
		r.carry[id] = combat.Vitals{HP: min(v.HP, player.MaxHP), SP: min(v.SP, player.MaxSP)}
	}
	for s := range r.subs {
		if s.player == id {
			r.sendRest(s)
		}
	}
	return nil
}

// noteWear 把這一關對主手武器的磨損記進 res。
func (r *Room) noteWear(id string, res *Result) {
	h := r.heroes[r.heroIndex(id)]
	res.WeaponID = h.WeaponID
	if h.Weapon == nil {
		return
	}
	durability, broken := r.battle.Durability(id)
	res.EquipmentID = h.Weapon.EquipmentID
	res.Wear = max(0, r.dur[id]-durability)
	res.Broken = broken
}

// applyWear 在結算後更新房間裡的耐久；武器碎裂時角色改為徒手，移除武器提供的能力值。
func (r *Room) applyWear(id string, res Result) {
	i := r.heroIndex(id)
	h := r.heroes[i]
	if h.Weapon == nil {
		return
	}
	if !res.Broken {
		r.dur[id] = max(1, r.dur[id]-res.Wear)
		w := *h.Weapon
		w.Durability = r.dur[id]
		r.heroes[i].Weapon = &w
		return
	}
	w := *h.Weapon
	h.WeaponID, h.SkillIDs, h.Weapon = "", nil, nil
	h.Attack, h.Strength, h.Agility, h.Defense = max(0, h.Attack-w.Attack), max(0, h.Strength-w.Strength), max(0, h.Agility-w.Agility), max(0, h.Defense-w.Defense)
	r.dur[id] = 0
	r.broke[id] = true
	player, weapon, err := r.build(h, id)
	if err != nil { // 拳頭在載入時已驗證；沿用舊設定讓這趟能繼續
		slog.Error("武器碎裂後無法改用拳頭", "player", id, "error", err)
		return
	}
	r.heroes[i], r.base[i] = h, player
	r.actors[id] = r.actor(h, player, weapon)
}
