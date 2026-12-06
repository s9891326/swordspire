// Package combat 是戰鬥引擎：以 tick 推進的狀態機。
//
// 引擎不做任何 I/O，也不讀系統時間；tick 由呼叫端呼叫 Step 推進，亂數由呼叫端注入，
// 因此相同的設定、亂數序列與指令序列一定得到相同結果。
// Battle 不可供多個 goroutine 同時使用。
package combat

import (
	"errors"
	"fmt"
	"math"

	"github.com/s9891326/swordspire/internal/content"
)

// Tick 是戰鬥內的時間單位，一個 tick 為 100ms。
type Tick int

// Random 產生 [0, 1) 的亂數；*math/rand/v2.Rand 符合此介面。
type Random interface {
	Float64() float64
}

// Rules 是整場戰鬥共用的數值。
type Rules struct {
	CriticalChance     float64 // 0 到 1
	CriticalMultiplier float64 // 至少 1
	WeaknessMultiplier float64 // 攻擊屬性命中弱點時的倍率，至少 1
	VarianceMin        float64 // 傷害浮動下限
	VarianceMax        float64 // 傷害浮動上限
	// SP 回復量，單位是每 10 tick 回復的點數；可行動時用 Idle，其餘階段用 Busy。
	SPRegenIdle int
	SPRegenBusy int
	// BreakDuration 是攻擊被招架後的破綻時間，至少 1。
	BreakDuration Tick
	// AIStaleTicks 是怪物招式閒置到選招權重加倍所需的 tick 數，0 表示不加成。
	AIStaleTicks Tick
	// ParryThreat 是招架成功增加的仇恨。
	ParryThreat int
	// SwitchMultiplier 是招架者的隊友命中破綻中敵人的傷害倍率，至少 1。
	SwitchMultiplier float64
	// SwitchSP 是被接手的招架者回復的 SP。
	SwitchSP int
	// ReviveRatio 是過關後倒地的自動戰鬥角色起身時的 HP 比例，0 表示不起身。
	ReviveRatio float64
	// Auto 只影響自動戰鬥角色，以及怪物對自動防禦者的選擇。
	Auto AutoRules
	// PartPerStrength 是超過 StrengthBaseline 的每點力量讓部位傷害增加的比例。
	PartPerStrength  float64
	StrengthBaseline int
	// Status 是狀態異常的數值；Combo 是連擊的數值。
	Status content.StatusRules
	Combo  content.ComboRules
	// BasicWear 與 SkillWear 是普通攻擊與劍技每次出手消耗的武器耐久；劍技可用 Skill.Wear 覆寫。
	BasicWear int
	SkillWear int
}

// RulesFromContent 將資料檔的戰鬥數值轉成引擎使用的定義。
func RulesFromContent(r content.CombatRules) Rules {
	return Rules{
		CriticalChance:     r.Damage.CriticalChance,
		CriticalMultiplier: r.Damage.CriticalMultiplier,
		WeaknessMultiplier: r.Damage.WeaknessMultiplier,
		VarianceMin:        r.Damage.VarianceMin,
		VarianceMax:        r.Damage.VarianceMax,

		SPRegenIdle:      r.SPRegenIdle,
		SPRegenBusy:      r.SPRegenBusy,
		BreakDuration:    Tick(r.BreakDuration),
		AIStaleTicks:     Tick(r.AIStaleTicks),
		ParryThreat:      r.ParryThreat,
		SwitchMultiplier: r.Switch.DamageMultiplier,
		SwitchSP:         r.Switch.SPRestore,
		ReviveRatio:      r.ReviveRatio,
		Auto:             AutoRulesFromContent(r),

		PartPerStrength:  r.Attributes.PartPerStrength,
		StrengthBaseline: r.Attributes.StrengthBaseline,

		Status: r.Status,
		Combo:  r.Combo,

		BasicWear: r.Durability.BasicWear,
		SkillWear: r.Durability.SkillWear,
	}
}

// Attack 是一種攻擊動作的定義。
type Attack struct {
	Type          content.AttackType
	Multiplier    float64 // 每一段判定的倍率
	Windup        Tick    // 下指令到第一段判定的時間，至少 1
	Recovery      Tick    // 最後一段判定後到可行動的時間
	Hits          int     // 判定次數，0 視為 1
	HitInterval   Tick    // 相鄰兩段判定的間隔，多段時至少 1
	Interruptible bool    // 前搖中受擊是否中斷
	Unparryable   bool    // 招架無效
	Unblockable   bool    // 格擋不減傷
	Area          bool    // 每段判定打中所有存活的敵人，不鎖定目標
	// PartMultiplier 是對部位的傷害倍率，0 視為 1。
	PartMultiplier float64
	// SummonID 非空時，判定不造成傷害，而是召喚 SummonCount 隻 SummonID（施放者名下最多 SummonMax 隻）。
	SummonID    string
	SummonCount int
	SummonMax   int
	// Inflict 非空時，命中且未被格擋時以 InflictChance 的機率施加狀態異常。
	Inflict       content.Status
	InflictChance float64
}

// Fighter 是參戰者進場時的設定。
type Fighter struct {
	ID          string
	Team        string // 相同 Team 視為隊友
	MaxHP       int
	MaxSP       int
	Attack      int // 武器攻擊力
	Strength    int
	Defense     int
	Weaknesses  []content.AttackType
	BasicAttack Attack
	Skills      []Skill
	Defenses    Defenses
	// Items 是帶進戰鬥的消耗品；自動戰鬥角色依順序使用。
	Items []Item
	// CriticalBonus 加在共用暴擊率上，0 到 1。
	CriticalBonus float64
	// BreakBonus 是招架成功時延長敵人破綻的時間。
	BreakBonus Tick
	// SPRegenBonus 是每 10 tick 額外回復的 SP，可行動與其他階段都適用。
	SPRegenBonus int
	// SPRegenPct 是 SP 回復量增加的百分比，套用在基礎回復量與 SPRegenBonus 的合計上。
	SPRegenPct int
	// ParryBoost 非 nil 時，招架成功後的一段時間內這位參戰者的攻擊傷害提高。
	ParryBoost *ParryBoost
	// Moves 非空時由引擎的怪物 AI 在可行動時下指令，這種參戰者可以沒有普通攻擊。
	Moves []Move
	// Auto 非 nil 時由引擎依戰鬥模式下指令，不可與 Moves 並用。
	Auto *Auto
	// Phases 是怪物的後續階段，Moves 是第一階段；Enrage 為 nil 表示不會狂暴。
	Phases []BossPhase
	Enrage *Enrage
	// Carry 非 nil 時以這些 HP 與 SP 進場，而不是全滿；用於爬塔的下一關。
	Carry *Vitals
	// Parts 是怪物的可破壞部位。
	Parts []Part
	// Summons 是這隻怪物能召喚的小怪範本，以 Attack.SummonID 索引；範本不可再召喚。
	Summons map[string]Fighter
	// LastHit 為 true 時，這隻怪物被擊倒會送出最後一擊事件。
	LastHit bool
	// FleeAfter 大於 0 時，這隻怪物到這個 tick 仍存活就逃離戰鬥（MON-06）；
	// 自動戰鬥角色優先攻擊會逃跑的敵人。
	FleeAfter Tick
	// Immune 是不會陷入的狀態異常。
	Immune []content.Status
	// Gear 非 nil 時，主手武器有耐久：出手消耗、歸零後碎裂並改用拳頭（CRF-10）。
	Gear *Gear
}

// ParryBoost 是招架成功後的攻擊提升。
type ParryBoost struct {
	Ratio    float64 // 傷害增加的比例，大於 0
	Duration Tick    // 招架成功的 tick 到 tick+Duration 之間（含兩端）的判定享有提升，至少 1
}

// Vitals 是參戰者進場時的 HP 與 SP。
type Vitals struct {
	HP, SP int
}

// Phase 是參戰者目前在動作生命週期中的階段。
type Phase string

// 攻擊的生命週期：PhaseReady → PhaseWindup → 判定 → PhaseRecovery → PhaseReady；
// 多段判定時，兩段之間為 PhaseActive。
// 防禦的生命週期：PhaseReady → PhaseWindup → PhaseGuard → PhaseRecovery → PhaseReady。
// 攻擊被招架時進入 PhaseBroken（破綻），時間到後回到 PhaseReady。
const (
	PhaseReady    Phase = "ready"
	PhaseWindup   Phase = "windup"
	PhaseActive   Phase = "active"
	PhaseRecovery Phase = "recovery"
	PhaseDefeated Phase = "defeated"
	PhaseGuard    Phase = "guard"
	PhaseBroken   Phase = "broken"
	PhaseStunned  Phase = "stunned" // 暈眩中，不能行動
)

// State 是參戰者目前的狀態。
type State struct {
	HP    int
	SP    int
	Phase Phase
	// PhaseEnd 是目前階段結束的 tick：攻擊的前搖與判定中為下一段判定的 tick，
	// 防禦前搖為架勢生效的 tick，迴避與招架架勢為窗口關閉的 tick，
	// 硬直、破綻與暈眩時為結束的 tick；其他階段（含格擋架勢）為 0。
	PhaseEnd Tick
	TargetID string // 單體攻擊的前搖與判定中鎖定的目標
}

type fighter struct {
	Fighter
	State
	action      action          // 最近一次被接受的動作
	readyAt     map[string]Tick // 劍技 ID → 冷卻結束的 tick
	itemReadyAt map[string]Tick // 道具 ID → 冷卻結束的 tick
	spProgress  int             // 尚未滿 1 點的 SP 回復量
	// 尚未滿 1 點的格擋消耗；解除架勢後保留，避免反覆格擋規避消耗。
	drainProgress int
	parried       bool // 本 tick 招架成功
	boostedUntil  Tick // 招架後攻擊提升的最後一個 tick；0 表示從未招架成功
	// 以下描述最近一次破綻，只在 PhaseBroken 時有意義。
	brokenAt   Tick       // 破綻開始的 tick
	parriers   []*fighter // 造成這次破綻的招架者
	switched   bool       // 這次破綻已有隊友接手
	ailments   []ailment  // 依 content.Statuses 的順序；until 為 0 表示沒有該狀態
	stunImmune Tick       // 這個 tick 之前不會再次暈眩
	chain      chain      // 最近一次打完、可接續連擊的劍技
	// 以下只用於怪物 AI。
	usedAt  map[string]Tick // 劍技 ID → 最近一次施放的 tick
	phase   int             // 已進入的後續階段數
	enraged bool            // 已狂暴
	threat  map[string]int  // 敵人 ID → 仇恨
	parts   []partState
	// summoner 是召喚這隻小怪的參戰者 ID，非小怪為空；summoned 是自己已召喚的隻數。
	summoner string
	summoned int
	killer   string // 擊倒這位參戰者的 ID
	fled     bool   // 已逃離戰鬥；Phase 同時是 PhaseDefeated
	// 以下只用於自動戰鬥。
	mode    Mode       // 目前生效的戰鬥模式，非自動戰鬥角色為空
	pending []pending  // 已決定、等待下指令的防禦
	holding []incoming // 目前格擋架勢要擋的攻擊
	seq     int        // 已被接受的攻擊次數，用來辨認某一次攻擊
	// 以下只用於有武器耐久的角色。
	durability int  // 剩餘耐久
	unarmed    bool // 武器已碎裂，改用拳頭
}

type action struct {
	kind     CommandKind
	skillID  string
	itemID   string // 只用於使用道具
	attack   Attack // 只用於攻擊；使用道具時只有可打斷的標記
	hitsLeft int
	window   Tick // 只用於迴避與招架
	recovery Tick
}

// Battle 是一場戰鬥。
type Battle struct {
	rules Rules
	rng   Random
	tick  Tick
	order []*fighter // 進場順序，決定同一 tick 內的處理順序
	byID  map[string]*fighter
	// afflicting 是本 tick 判定中擲中、等到 tick 末段才生效的狀態異常。
	afflicting []affliction
	// ended 表示已分出勝負；winner 是勝方隊伍，同歸於盡時為空。
	ended  bool
	winner string
}

// New 建立一場戰鬥，起始 tick 為 0，所有人可行動；HP、SP 全滿，有 Carry 的參戰者除外。
func New(rules Rules, fighters []Fighter, rng Random) (*Battle, error) {
	if rng == nil {
		return nil, errors.New("建立戰鬥：未提供亂數來源")
	}
	if err := rules.validate(); err != nil {
		return nil, fmt.Errorf("建立戰鬥：%w", err)
	}
	b := &Battle{rules: rules, rng: rng, byID: map[string]*fighter{}}
	for i, f := range fighters {
		if err := f.validate(); err != nil {
			return nil, fmt.Errorf("建立戰鬥：第 %d 位參戰者 %q：%w", i+1, f.ID, err)
		}
		if b.byID[f.ID] != nil {
			return nil, fmt.Errorf("建立戰鬥：參戰者 ID %q 重複", f.ID)
		}
		b.enlist(f.clone())
	}
	if err := validateModes(fighters); err != nil {
		return nil, fmt.Errorf("建立戰鬥：%w", err)
	}
	return b, nil
}

// enlist 讓 f（已複製、已驗證）加入戰鬥並排在進場順序的最後。
func (b *Battle) enlist(f Fighter) *fighter {
	entry := &fighter{
		Fighter:     f,
		State:       State{HP: f.MaxHP, SP: f.MaxSP, Phase: PhaseReady},
		readyAt:     map[string]Tick{},
		itemReadyAt: map[string]Tick{},
		usedAt:      map[string]Tick{},
		threat:      map[string]int{},
		ailments:    make([]ailment, len(content.Statuses)),
	}
	for _, p := range f.Parts {
		entry.parts = append(entry.parts, partState{Part: p, hp: p.MaxHP})
	}
	if f.Auto != nil {
		entry.mode = f.Auto.Mode
	}
	if f.Gear != nil {
		entry.durability = f.Gear.Durability
	}
	if f.Carry != nil {
		entry.HP, entry.SP = f.Carry.HP, f.Carry.SP
	}
	b.order = append(b.order, entry)
	b.byID[f.ID] = entry
	return entry
}

// Tick 回傳最後一次 Step 處理的 tick。
func (b *Battle) Tick() Tick { return b.tick }

// State 回傳指定參戰者的狀態副本；找不到時第二個值為 false。
func (b *Battle) State(id string) (State, bool) {
	f, ok := b.byID[id]
	if !ok {
		return State{}, false
	}
	return f.State, true
}

// CooldownEnd 回傳指定劍技冷卻結束的 tick；從未施放或找不到時為 0。
func (b *Battle) CooldownEnd(fighterID, skillID string) Tick {
	f, ok := b.byID[fighterID]
	if !ok {
		return 0
	}
	return f.readyAt[skillID]
}

func (r Rules) validate() error {
	switch {
	case !within(r.CriticalChance, 0, 1):
		return errors.New("暴擊率必須介於 0 到 1")
	case !within(r.CriticalMultiplier, 1, math.MaxFloat64):
		return errors.New("暴擊倍率必須至少為 1")
	case !within(r.WeaknessMultiplier, 1, math.MaxFloat64):
		return errors.New("弱點倍率必須至少為 1")
	case !within(r.VarianceMax, 0, math.MaxFloat64) || !within(r.VarianceMin, 0, r.VarianceMax) || r.VarianceMin == 0:
		return errors.New("傷害浮動必須滿足 0 < 下限 <= 上限")
	case r.SPRegenBusy < 0 || r.SPRegenIdle < r.SPRegenBusy:
		return errors.New("SP 回復量必須滿足 0 <= 行動中 <= 可行動")
	case r.BreakDuration < 1:
		return errors.New("破綻時間必須至少 1 tick")
	case r.AIStaleTicks < 0 || r.ParryThreat < 0:
		return errors.New("招式閒置時間與招架仇恨不可為負")
	case !within(r.SwitchMultiplier, 1, math.MaxFloat64) || r.SwitchSP < 0:
		return errors.New("切換倍率必須至少為 1，回復的 SP 不可為負")
	case !within(r.ReviveRatio, 0, 1):
		return errors.New("起身 HP 比例必須介於 0 到 1")
	}
	if err := r.validateStatus(); err != nil {
		return err
	}
	return r.Auto.validate()
}

func (f Fighter) validate() error {
	switch {
	case f.ID == "":
		return errors.New("缺少 ID")
	case f.Team == "":
		return errors.New("缺少隊伍")
	case f.MaxHP < 1:
		return errors.New("HP 上限必須至少為 1")
	case !within(f.CriticalBonus, 0, 1):
		return errors.New("暴擊率加成必須介於 0 到 1")
	case f.BreakBonus < 0 || f.SPRegenBonus < 0 || f.SPRegenPct < 0:
		return errors.New("破綻加成與 SP 回復加成不可為負")
	case f.ParryBoost != nil && (!(f.ParryBoost.Ratio > 0) || f.ParryBoost.Duration < 1):
		return errors.New("招架後攻擊提升的比例必須大於 0、持續時間至少 1")
	case f.FleeAfter < 0 || (f.FleeAfter > 0 && len(f.Moves) == 0):
		return errors.New("逃跑時間不可為負，且只能用在由 AI 控制的怪物")
	case f.MaxSP < 0 || f.Attack < 0 || f.Strength < 0 || f.Defense < 0:
		return errors.New("SP、攻擊力、力量、防禦不可為負")
	case f.Carry != nil && (f.Carry.HP < 1 || f.Carry.HP > f.MaxHP || f.Carry.SP < 0 || f.Carry.SP > f.MaxSP):
		return errors.New("帶入的 HP 需介於 1 與上限，SP 需介於 0 與上限")
	}
	if f.Gear != nil {
		if err := f.Gear.validate(); err != nil {
			return err
		}
	}
	if len(f.Moves) == 0 || f.BasicAttack != (Attack{}) {
		if err := f.BasicAttack.validate(); err != nil {
			return fmt.Errorf("普通攻擊：%w", err)
		}
	}
	seen := map[string]bool{}
	for _, s := range f.Skills {
		if err := s.validate(); err != nil {
			return fmt.Errorf("劍技 %q：%w", s.ID, err)
		}
		if seen[s.ID] {
			return fmt.Errorf("劍技 %q 重複", s.ID)
		}
		seen[s.ID] = true
	}
	items := map[string]bool{}
	for _, i := range f.Items {
		if err := i.validate(); err != nil {
			return fmt.Errorf("道具 %q：%w", i.ID, err)
		}
		if items[i.ID] {
			return fmt.Errorf("道具 %q 重複", i.ID)
		}
		items[i.ID] = true
	}
	if err := f.validatePhases(seen); err != nil {
		return err
	}
	if err := f.validateParts(seen); err != nil {
		return err
	}
	if err := f.validateSummons(); err != nil {
		return err
	}
	if err := validateMoves(f.Moves, seen); err != nil {
		return err
	}
	if f.Auto != nil {
		if len(f.Moves) > 0 {
			return errors.New("怪物招式與自動戰鬥不可並用")
		}
		if err := f.Auto.validate(); err != nil {
			return err
		}
	}
	return f.Defenses.validate()
}

func (a Attack) validate() error {
	switch {
	case !within(a.Multiplier, 0, math.MaxFloat64) || a.Multiplier == 0:
		return errors.New("倍率必須大於 0")
	case a.Windup < 1:
		return errors.New("前搖必須至少 1 tick")
	case a.Recovery < 0:
		return errors.New("硬直不可為負")
	case a.Hits < 0:
		return errors.New("判定次數不可為負")
	case a.Hits > 1 && a.HitInterval < 1:
		return errors.New("多段判定的間隔必須至少 1 tick")
	}
	return a.validateInflict()
}

// within 回報 v 是否在 [lo, hi] 內；NaN 一律回報 false。
func within(v, lo, hi float64) bool { return v >= lo && v <= hi }
