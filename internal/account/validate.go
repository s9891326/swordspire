package account

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/s9891326/swordspire/internal/content"
)

// 外部送來的角色資料的上限，遠高於正常遊玩會達到的數值，只用來避免異常資料讓遊戲出錯。
const (
	maxAmount     = 1_000_000_000 // 數量、晶幣與次數
	maxGearStat   = 100_000       // 單件裝備的能力值
	maxGearCount  = 5_000         // 持有的裝備件數
	maxEntries    = 10_000        // 其他清單的項目數
	maxGearString = 64            // 裝備自訂名稱與製作者的字數
	maxGainItems  = 1_000         // 一次結算中單一道具的數量
)

// Validate 檢查來自外部（匯入的存檔、其他玩家的瀏覽器）的角色資料能否安全使用。
// 只確認格式與範圍，不判斷資料是否經由正常遊玩取得。
func (s *Characters) Validate(c Character) error {
	rules := s.content.Character
	if err := s.CheckProfile(c.Name, c.Level, c.WeaponID); err != nil {
		return err
	}
	points := []int{c.UnspentPoints, c.StrengthPoints, c.AgilityPoints, c.VitalityPoints, c.SpiritPoints, c.LuckPoints}
	left := rules.PerLevel.AttributePoints * (c.Level - 1)
	for _, n := range points {
		if n < 0 || n > left {
			return errors.New("屬性點超出範圍")
		}
		left -= n
	}
	for _, n := range []int{c.Exp, c.Coins, c.Forging, c.Record.Clears, c.Record.Wipes, c.Record.HighestFloor,
		c.Record.Damage, c.Record.Taken, c.Record.Parries, c.Record.Switches} {
		if n < 0 {
			return errors.New("數值不可為負")
		}
	}
	if c.Coins > maxAmount || c.Forging > maxAmount {
		return errors.New("數值超出範圍")
	}
	tower := s.content.Rules.Tower
	if len(c.UnlockedStages) > len(tower.Layers) {
		return errors.New("解鎖的樓層超出範圍")
	}
	for _, stage := range c.UnlockedStages {
		if stage < 0 || stage > tower.StagesPerLayer {
			return errors.New("解鎖的起始關超出範圍")
		}
	}
	if len(c.Counters) > maxEntries || len(c.Quests) > maxEntries || len(c.LockedItems) > maxEntries {
		return errors.New("紀錄過多")
	}
	if err := checkCounts(c.Counters, nil); err != nil {
		return fmt.Errorf("累計次數: %w", err)
	}
	if err := checkCounts(c.Items, func(id string) bool { i, ok := s.content.Items[id]; return ok && i.Equipment == nil }); err != nil {
		return fmt.Errorf("道具: %w", err)
	}
	if err := checkCounts(c.Proficiency, func(id string) bool { _, ok := s.content.Weapons[id]; return ok }); err != nil {
		return fmt.Errorf("熟練度: %w", err)
	}
	for weapon, skills := range c.Loadouts {
		if _, ok := s.content.Weapons[weapon]; !ok || len(skills) > rules.SkillSlots {
			return errors.New("劍技欄不正確")
		}
		for _, id := range skills {
			if _, ok := s.content.Skills[id]; !ok {
				return fmt.Errorf("沒有劍技 %q", id)
			}
		}
	}
	return s.validateGear(c.Equipment)
}

// Inspect 檢查來自外部的角色資料，並算出能力值等衍生資料。
func (s *Characters) Inspect(c Character) (Sheet, error) {
	if err := s.Validate(c); err != nil {
		return Sheet{}, err
	}
	return s.sheet(c)
}

// CheckProfile 檢查來自外部、只供顯示的角色資料。
func (s *Characters) CheckProfile(name string, level int, weaponID string) error {
	if n := utf8.RuneCountInString(name); n < minName || n > maxName || !namePattern.MatchString(name) {
		return errors.New("角色名稱不正確")
	}
	if _, ok := s.content.Weapons[weaponID]; !ok {
		return fmt.Errorf("沒有武器 %q", weaponID)
	}
	if level < 1 || level > s.content.Character.Level.Max {
		return errors.New("等級超出範圍")
	}
	return nil
}

// validateGain 檢查來自外部的結算內容，避免異常資料寫壞存檔。
func (s *Characters) validateGain(g Gain) error {
	if _, ok := s.content.Weapons[g.WeaponID]; !ok && g.WeaponID != "" {
		return fmt.Errorf("沒有武器 %q", g.WeaponID)
	}
	r := g.Record
	for _, n := range []int{g.Exp, g.Coins, g.Proficiency, g.Wear.Amount, r.Clears, r.Wipes, r.HighestFloor,
		r.Damage, r.Taken, r.Parries, r.Switches} {
		if n < 0 || n > maxAmount {
			return errors.New("數值超出範圍")
		}
	}
	for _, items := range []map[string]int{g.Items, g.Used} {
		if err := checkCounts(items, func(id string) bool { _, ok := s.content.Items[id]; return ok }); err != nil {
			return fmt.Errorf("道具: %w", err)
		}
		for _, n := range items {
			if n > maxGainItems {
				return errors.New("道具數量超出範圍")
			}
		}
	}
	if len(g.Kills) > maxEntries {
		return errors.New("紀錄過多")
	}
	if err := checkCounts(g.Kills, nil); err != nil {
		return fmt.Errorf("擊倒數: %w", err)
	}
	tower := s.content.Rules.Tower
	for _, stage := range g.Unlocks {
		if stage < 1 || stage > len(tower.Layers)*tower.StagesPerLayer {
			return errors.New("解鎖的起始關超出範圍")
		}
	}
	return nil
}

// checkCounts 檢查數量都在範圍內，known 非 nil 時鍵也要是已知的。
func checkCounts(counts map[string]int, known func(id string) bool) error {
	for id, n := range counts {
		if known != nil && !known(id) {
			return fmt.Errorf("沒有 %q", id)
		}
		if n < 0 || n > maxAmount {
			return errors.New("數量超出範圍")
		}
	}
	return nil
}

func (s *Characters) validateGear(gear []Equipment) error {
	if len(gear) > maxGearCount {
		return errors.New("裝備過多")
	}
	ids := map[int64]bool{}
	worn := map[Slot]bool{}
	for _, e := range gear {
		def := s.content.Items[e.ItemID].Equipment
		if def == nil {
			return fmt.Errorf("沒有裝備 %q", e.ItemID)
		}
		if e.ID <= 0 || ids[e.ID] {
			return errors.New("裝備編號不正確")
		}
		ids[e.ID] = true
		if e.Slot != SlotNone {
			if worn[e.Slot] || e.Slot.kind() != def.Slot {
				return errors.New("裝備欄不正確")
			}
			worn[e.Slot] = true
		}
		for _, n := range []int{e.Attack, e.Defense, e.Strength, e.Agility, e.Durability, e.MaxDurability, e.Quality, e.Enhance} {
			if n < -maxGearStat || n > maxGearStat {
				return errors.New("裝備能力值超出範圍")
			}
		}
		if e.Durability < 0 || e.Durability > e.MaxDurability || e.Enhance != len(e.EnhanceSteps) {
			return errors.New("裝備狀態不正確")
		}
		// 主手武器一定有耐久，否則不會磨損。
		if def.Slot == content.SlotMainHand && def.Durability > 0 && e.Durability == 0 {
			return errors.New("武器耐久不正確")
		}
		if utf8.RuneCountInString(e.Name) > maxGearString || utf8.RuneCountInString(e.Maker) > maxGearString {
			return errors.New("裝備名稱過長")
		}
	}
	return nil
}
