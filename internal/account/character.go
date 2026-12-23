package account

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/s9891326/swordspire/internal/content"
)

const (
	minName = 2
	maxName = 12
)

var (
	// ErrNoCharacter 表示帳號還沒有角色。
	ErrNoCharacter = errors.New("尚未建立角色")
	// ErrCharacterExists 表示帳號已經有角色。
	ErrCharacterExists = errors.New("這個帳號已經有角色")
	// ErrNameTaken 表示角色名稱已被使用。
	ErrNameTaken = errors.New("這個角色名稱已被使用")
)

// 角色名稱只接受中文字（基本區與擴充 A 區）、半形英文字母與數字，
// 避免空白、控制字元與外形相似的字元冒充他人。
var namePattern = regexp.MustCompile(`^[A-Za-z0-9\x{3400}-\x{4DBF}\x{4E00}-\x{9FFF}]+$`)

// Character 是保存下來的角色狀態。
type Character struct {
	Name     string
	WeaponID string
	Level    int
	Exp      int // 目前等級累積的經驗

	UnspentPoints  int
	StrengthPoints int // 已分配到力量的屬性點
	AgilityPoints  int
	VitalityPoints int
	SpiritPoints   int
	LuckPoints     int

	Coins int
	// UnlockedStages 的第 i 項是第 i+1 層已解鎖的最高起始關（層內關數），0 代表該層尚未開放；
	// 第 1 層第 1 關不需解鎖，所以可以是空的。可選的起始關見 content.Tower.StartStages。
	UnlockedStages []int
	Forging        int            // 鍛造熟練度
	Proficiency    map[string]int // 武器 ID → 熟練度
	Items          map[string]int // 素材與消耗品的道具 ID → 數量
	Equipment      []Equipment    // 持有的裝備，含穿在身上的
	// LockedItems 是已鎖定的道具 ID（由小到大）：不能賣出，也不會被製作與強化消耗。
	LockedItems []string
	// Loadouts 是武器 ID → 配置在劍技欄的劍技；沒有該武器的項目代表使用預設。
	Loadouts map[string][]string
	Record   Record // 戰鬥紀錄統計
	// Counters 是累計次數，鍵是 "kill:怪物 ID"、"craft:配方 ID"（任務進度）與
	// "event:怪物 ID:日期"（限時活動魔王當天的擊倒次數）。
	Counters map[string]int
	// Quests 是已領過獎的任務 ID。
	Quests map[string]bool
	// Title 是掛上稱號的成就 ID，空字串代表沒有。
	Title string
}

// CharacterStore 保存角色。
type CharacterStore interface {
	// CreateCharacter 新增角色；可能回傳 ErrCharacterExists 或 ErrNameTaken。
	CreateCharacter(ctx context.Context, accountID int64, c Character) error
	// Character 取得帳號的角色；沒有時回傳 ErrNoCharacter。
	Character(ctx context.Context, accountID int64) (Character, error)
	// UpdateCharacter 在單一 transaction 中鎖定角色、套用 change 並保存，回傳保存後的狀態。
	// change 回傳錯誤時不保存。數量歸零的道具移除；不在 Character.Equipment 裡的已保存裝備刪除（賣出）。
	UpdateCharacter(ctx context.Context, accountID int64, change func(*Character) error) (Character, error)
	// UpdateCharacterOnce 同 UpdateCharacter，但同一個角色的同一個 requestID 只會執行一次：
	// 已執行過就不呼叫 change，直接回傳目前的狀態。change 回傳錯誤時不記錄 requestID，可以重試。
	UpdateCharacterOnce(ctx context.Context, accountID int64, requestID string, change func(*Character) error) (Character, error)
}

// Stats 是角色目前的能力值。
type Stats struct {
	HP       int
	SP       int
	Attack   int // 武器攻擊力
	Defense  int
	Strength int
	Agility  int
	Vitality int // 效果已算進 HP 與 Defense
	Spirit   int // 最大 SP 的效果已算進 SP
	Luck     int
	// Effects 是穿在身上的飾品特效合併後的結果。
	Effects content.Effects
}

// Sheet 是角色狀態與由遊戲數值算出的能力。
type Sheet struct {
	Character
	Stats    Stats
	ExpNext  int      // 升到下一級需要的經驗；已滿級時為 0
	SkillIDs []string // 目前武器出戰時使用的劍技（劍技欄）
	// MainHand 是穿在主手的武器；主手空著（武器碎裂後）時為 nil，這時以拳頭出戰。
	MainHand *Equipment
	// Unarmed 為 true 代表主手空著，以拳頭出戰。
	Unarmed bool
}

// Gain 是一場戰鬥結束時要存進角色的收穫。
type Gain struct {
	WeaponID    string // 戰鬥中使用的武器
	Exp         int
	Coins       int
	Items       map[string]int
	Proficiency int
	Used        map[string]int // 戰鬥中消耗掉的道具
	// Wear 是主手武器的磨損與碎裂；EquipmentID 為 0 時不處理。
	Wear   Wear
	Record Record         // 要累加的戰鬥紀錄
	Kills  map[string]int // 擊倒的怪物 ID → 數量，累計到任務進度
	// Unlocks 是擊敗樓層 BOSS 而解鎖的起始關（全塔序號）；只會往上調整，不會降低。
	Unlocks []int
	// EventKill 表示擊倒了限時活動魔王：當天第一次擊倒另外取得活動獎勵（MON-07）。
	EventKill bool
}

// Progress 是套用 Gain 後的變化。
type Progress struct {
	Level        int // 結算後的等級
	LevelsGained int
	PointsGained int
	Proficiency  int      // 結算後該武器的熟練度
	Unlocked     []string // 這次解鎖的劍技
	// Bonus 是當天第一次擊倒活動魔王另外取得的道具；沒有時是 nil。
	Bonus map[string]int
	// Broken 是這次碎裂的武器名稱。
	Broken []string
}

// Characters 是角色操作，可由多個 goroutine 同時使用。
type Characters struct {
	store   CharacterStore
	content *content.Content
	roll    Roller           // nil 代表使用 math/rand/v2
	now     func() time.Time // nil 代表 time.Now
	salt    []byte           // 命名鑄劍的保密鹽值
}

// NewCharacters 建立 Characters。
func NewCharacters(store CharacterStore, c *content.Content) *Characters {
	return &Characters{store: store, content: c}
}

// Create 為帳號建立 1 級角色。
func (s *Characters) Create(ctx context.Context, accountID int64, name, weaponID string) (Sheet, error) {
	if n := utf8.RuneCountInString(name); n < minName || n > maxName || !namePattern.MatchString(name) {
		return Sheet{}, &InputError{Message: fmt.Sprintf("角色名稱需為 %d～%d 個中文字、英文字母或數字", minName, maxName)}
	}
	if _, ok := s.content.Weapons[weaponID]; !ok {
		return Sheet{}, &InputError{Message: "沒有這種武器"}
	}
	c := Character{
		Name: name, WeaponID: weaponID, Level: 1,
		Proficiency: map[string]int{}, Items: map[string]int{},
		Equipment: s.starter(s.content.Weapons[weaponID]),
	}
	for _, stack := range s.content.Character.StarterItems {
		c.Items[stack.ItemID] = stack.Quantity
	}
	if err := s.store.CreateCharacter(ctx, accountID, c); err != nil {
		return Sheet{}, fmt.Errorf("建立角色: %w", err)
	}
	// 重新讀取以取得裝備的編號。
	return s.Get(ctx, accountID)
}

// Get 回傳帳號的角色；沒有時回傳 ErrNoCharacter。
func (s *Characters) Get(ctx context.Context, accountID int64) (Sheet, error) {
	c, err := s.store.Character(ctx, accountID)
	if err != nil {
		return Sheet{}, fmt.Errorf("讀取角色: %w", err)
	}
	return s.sheet(c)
}

// Points 是要分配到各能力的屬性點。
type Points struct {
	Strength, Agility, Vitality, Spirit, Luck int
}

// Allocate 把尚未分配的屬性點加到各項能力。
func (s *Characters) Allocate(ctx context.Context, accountID int64, p Points) (Sheet, error) {
	amounts := []int{p.Strength, p.Agility, p.Vitality, p.Spirit, p.Luck}
	if slices.Min(amounts) < 0 || slices.Max(amounts) == 0 {
		return Sheet{}, &InputError{Message: "分配的點數需為正整數"}
	}
	c, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		// 逐項扣除，避免很大的數相加溢位。
		left := c.UnspentPoints
		for _, n := range amounts {
			if n > left {
				return &InputError{Message: "屬性點不足"}
			}
			left -= n
		}
		c.UnspentPoints = left
		c.StrengthPoints += p.Strength
		c.AgilityPoints += p.Agility
		c.VitalityPoints += p.Vitality
		c.SpiritPoints += p.Spirit
		c.LuckPoints += p.Luck
		return nil
	})
	if err != nil {
		return Sheet{}, fmt.Errorf("分配屬性點: %w", err)
	}
	return s.sheet(c)
}

// Settle 把一場戰鬥的結果存進角色：經驗與升級、晶幣、道具與裝備、消耗品、武器熟練度。
// 呼叫端需確保同一場戰鬥只結算一次。
func (s *Characters) Settle(ctx context.Context, accountID int64, g Gain) (Progress, error) {
	var p Progress
	_, err := s.store.UpdateCharacter(ctx, accountID, func(c *Character) error {
		p = s.apply(c, g)
		return nil
	})
	if err != nil {
		return Progress{}, fmt.Errorf("結算角色: %w", err)
	}
	return p, nil
}

// SettleOnce 同 Settle，但同一個 id 只結算一次，重送時不重複入帳。g 來自其他玩家的瀏覽器，
// 不合法時不改變角色並回傳錯誤。
func (s *Characters) SettleOnce(ctx context.Context, accountID int64, id string, g Gain) error {
	if id == "" {
		return errors.New("結算缺少編號")
	}
	if err := s.validateGain(g); err != nil {
		return fmt.Errorf("結算內容不正確: %w", err)
	}
	if _, err := s.store.UpdateCharacterOnce(ctx, accountID, id, func(c *Character) error {
		s.apply(c, g)
		return nil
	}); err != nil {
		return fmt.Errorf("結算角色: %w", err)
	}
	return nil
}

// Preview 把 g 加到 c 上並回報變化，不寫入任何存檔。
func (s *Characters) Preview(c *Character, g Gain) Progress { return s.apply(c, g) }

// apply 把 g 加到 c 上並回報變化。
func (s *Characters) apply(c *Character, g Gain) Progress {
	rules := s.content.Character
	var p Progress

	c.Exp += g.Exp
	for next := s.expNext(c.Level); next > 0 && c.Exp >= next; next = s.expNext(c.Level) {
		c.Exp -= next
		c.Level++
		p.LevelsGained++
		p.PointsGained += rules.PerLevel.AttributePoints
	}
	if s.expNext(c.Level) == 0 {
		c.Exp = 0 // 滿級後不累積經驗
	}
	c.UnspentPoints += p.PointsGained
	p.Level = c.Level

	c.Coins += g.Coins
	c.Record = c.Record.Add(g.Record)
	for id, n := range g.Kills {
		c.count(counterKill+id, n)
	}
	c.unlock(s.content.Rules.Tower, g.Unlocks)
	if c.Items == nil {
		c.Items = map[string]int{}
	}
	if g.EventKill {
		p.Bonus = s.claimEvent(c)
		for id, n := range p.Bonus {
			c.Items[id] += n // 活動獎勵只有素材與消耗品
		}
	}
	// 依固定順序處理，裝備掉落的保存順序不隨 map 走訪改變。
	for _, id := range slices.Sorted(maps.Keys(g.Items)) {
		def := s.content.Items[id].Equipment
		if def == nil {
			c.Items[id] += g.Items[id]
			continue
		}
		for range g.Items[id] {
			c.Equipment = append(c.Equipment, newEquipment(id, *def))
		}
	}
	// 扣除不低於 0：同時進行的另一場戰鬥可能已經用掉。
	for id, n := range g.Used {
		if have, ok := c.Items[id]; ok {
			c.Items[id] = max(0, have-n)
		}
	}

	if name := s.wear(c, g.Wear); name != "" {
		p.Broken = append(p.Broken, name)
	}

	if g.WeaponID == "" { // 徒手出戰沒有熟練度
		return p
	}
	if c.Proficiency == nil {
		c.Proficiency = map[string]int{}
	}
	before := c.Proficiency[g.WeaponID]
	after := before + g.Proficiency
	c.Proficiency[g.WeaponID] = after
	p.Proficiency = after
	w := s.content.Weapons[g.WeaponID]
	for i, id := range w.SkillIDs {
		if need := w.UnlockAt[i]; need > before && need <= after {
			p.Unlocked = append(p.Unlocked, id)
		}
	}
	return p
}

// claimEvent 記下今天擊倒了活動魔王，當天第一次時回傳活動獎勵。
// 在保存角色的 transaction 中呼叫，同時進行的兩次擊倒只有一次拿得到。
func (s *Characters) claimEvent(c *Character) map[string]int {
	event := s.content.Rules.EventBoss
	if event == nil {
		return nil
	}
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	key := counterEvent + event.MonsterID + ":" + event.Day(now())
	first := c.Counters[key] == 0
	c.count(key, 1)
	if !first {
		return nil
	}
	out := map[string]int{}
	for _, stack := range event.FirstKill {
		out[stack.ItemID] += stack.Quantity
	}
	return out
}

// expNext 是等級 level 升級需要的經驗，已滿級時為 0。
func (s *Characters) expNext(level int) int {
	curve := s.content.Character.Level
	if level >= curve.Max {
		return 0
	}
	return curve.ExpBase + curve.ExpStep*(level-1)
}

// sheet 依遊戲數值算出角色的能力與已解鎖劍技。
func (s *Characters) sheet(c Character) (Sheet, error) {
	w, ok := s.content.Weapons[c.WeaponID]
	if !ok {
		return Sheet{}, fmt.Errorf("角色 %q 的武器 %q 不在遊戲內容中", c.Name, c.WeaponID)
	}
	rules := s.content.Character
	gained := c.Level - 1
	attr := s.content.Rules.Attributes
	sheet := Sheet{
		Character: c,
		Stats: Stats{
			HP:       rules.Base.HP + rules.PerLevel.HP*gained + attr.VitalityHP*c.VitalityPoints,
			SP:       rules.Base.SP + rules.PerLevel.SP*gained + attr.SpiritSP*c.SpiritPoints,
			Vitality: c.VitalityPoints,
			Spirit:   c.SpiritPoints,
			Luck:     c.LuckPoints,
			Strength: rules.Base.Strength + c.StrengthPoints,
			Agility:  rules.Base.Agility + c.AgilityPoints,
		},
		ExpNext: s.expNext(c.Level),
	}
	// 攻擊力與防禦由身上的裝備提供。
	for _, e := range c.Equipment {
		if e.Slot == SlotNone {
			continue
		}
		sheet.Stats.Attack += e.Attack
		sheet.Stats.Defense += e.Defense
		sheet.Stats.Strength += e.Strength
		sheet.Stats.Agility += e.Agility
		if def := s.content.Items[e.ItemID].Equipment; def != nil && def.Slot == content.SlotAccessory {
			sheet.Stats.Effects = sheet.Stats.Effects.Add(def.Effects)
		}
	}
	if attr.VitalityPerDefense > 0 {
		sheet.Stats.Defense += c.VitalityPoints / attr.VitalityPerDefense
	}
	sheet.Stats.Effects.DodgeChance = min(1, sheet.Stats.Effects.DodgeChance)
	if main, ok := c.MainHand(); ok {
		sheet.MainHand = &main
		sheet.SkillIDs = s.equippedSkills(c, w)
	} else {
		sheet.Unarmed = true
	}
	return sheet, nil
}

// unlock 記下解鎖的起始關（全塔序號），每層只保留最高的一關。
func (c *Character) unlock(tower content.Tower, starts []int) {
	for _, n := range starts {
		layer, stage := tower.Split(n)
		for len(c.UnlockedStages) < layer {
			c.UnlockedStages = append(c.UnlockedStages, 0)
		}
		c.UnlockedStages[layer-1] = max(c.UnlockedStages[layer-1], stage)
	}
}
