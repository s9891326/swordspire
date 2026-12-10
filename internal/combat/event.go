package combat

import "github.com/s9891326/swordspire/internal/content"

// CommandKind 是指令種類。
type CommandKind string

// 指令種類。
const (
	CommandBasicAttack CommandKind = "basic_attack" // 普通攻擊，不耗 SP
	CommandSkill       CommandKind = "skill"        // 劍技，需指定 SkillID
	CommandDodge       CommandKind = "dodge"        // 迴避
	CommandParry       CommandKind = "parry"        // 招架
	CommandBlock       CommandKind = "block"        // 舉起格擋架勢
	CommandRelease     CommandKind = "release"      // 解除格擋架勢
	CommandItem        CommandKind = "item"         // 使用道具，需指定 ItemID
)

// defensive 回報是否為進入防禦架勢的指令。
func (k CommandKind) defensive() bool {
	return k == CommandDodge || k == CommandParry || k == CommandBlock
}

// Command 是參戰者的意圖。
type Command struct {
	ActorID  string
	Kind     CommandKind
	TargetID string // 用於攻擊與道具
	SkillID  string // 只用於 CommandSkill
	ItemID   string // 只用於 CommandItem
}

// EventKind 是事件種類。
type EventKind string

// 引擎會送出的事件。
const (
	EventActionStarted   EventKind = "action_started"   // 指令被接受，開始前搖
	EventFeinted         EventKind = "feinted"          // ActorID 的 SkillID 是假動作，收招
	EventShifted         EventKind = "shifted"          // ActorID 放棄 SkillID 改出別招，緊接著新招的 EventActionStarted
	EventCommandRejected EventKind = "command_rejected" // 指令被拒絕，見 Reason
	EventHit             EventKind = "hit"              // 判定命中
	EventMissed          EventKind = "missed"           // 判定時目標已被擊敗
	EventInterrupted     EventKind = "interrupted"      // ActorID 的前搖被 TargetID 打斷
	EventDefeated        EventKind = "defeated"         // ActorID 的 HP 歸零
	EventFled            EventKind = "fled"             // ActorID 逃離戰鬥
	EventReady           EventKind = "ready"            // 硬直或破綻結束，可行動
	EventDodged          EventKind = "dodged"           // ActorID 的判定被 TargetID 迴避
	EventParried         EventKind = "parried"          // ActorID 的判定被 TargetID 招架
	EventBroken          EventKind = "broken"           // ActorID 因被 TargetID 招架而進入破綻
	EventGuardReleased   EventKind = "guard_released"   // ActorID 解除格擋
	EventGuardBroken     EventKind = "guard_broken"     // ActorID 的 SP 歸零而破防
	EventSwitched        EventKind = "switched"         // ActorID 接手招架者 TargetID
	EventModeChanged     EventKind = "mode_changed"     // ActorID 臨時改為 Mode
	EventPhaseChanged    EventKind = "phase_changed"    // ActorID 進入第 Phase 階段，台詞見 Line
	EventEnraged         EventKind = "enraged"          // ActorID 狂暴，台詞見 Line
	EventRevived         EventKind = "revived"          // ActorID 過關後起身，HP 為 TargetHP
	EventPartBroken      EventKind = "part_broken"      // ActorID 破壞了 TargetID 的部位 Part
	EventSummoned        EventKind = "summoned"         // ActorID 召喚了小怪 TargetID（MonsterID），HP 為 TargetHP
	EventStage           EventKind = "stage_event"      // 關卡間事件（StageEventID）；由戰鬥房間產生，引擎不輸出
	EventStageStarted    EventKind = "stage_started"    // 開始全塔序號 Floor 的關卡；由戰鬥房間產生，引擎不輸出
	EventLastHit         EventKind = "last_hit"         // ActorID 一擊擊倒了 TargetID，得到最後一擊獎勵
	EventItemUsed        EventKind = "item_used"        // ActorID 的道具對 TargetID 生效
	EventBattleEnded     EventKind = "battle_ended"     // 戰鬥結束，勝方是 Team
	EventStatusApplied   EventKind = "status_applied"   // ActorID 因 TargetID 陷入 Status
	EventStatusDamage    EventKind = "status_damage"    // ActorID 受到 TargetID 施加的 Status 傷害，HP 為 TargetHP
	EventStatusEnded     EventKind = "status_ended"     // ActorID 的 Status 結束，原因見 Cause
	EventWeaponBroken    EventKind = "weapon_broken"    // ActorID 的武器耐久歸零而碎裂，之後徒手戰鬥
)

// RejectReason 是指令被拒絕的原因。
type RejectReason string

// 拒絕原因。
const (
	RejectUnknownActor   RejectReason = "unknown_actor"
	RejectUnknownCommand RejectReason = "unknown_command"
	RejectUnknownSkill   RejectReason = "unknown_skill"  // 行動者沒有這個劍技
	RejectDefeated       RejectReason = "defeated"       // 行動者已被擊敗
	RejectBusy           RejectReason = "busy"           // 不是可行動狀態
	RejectInvalidTarget  RejectReason = "invalid_target" // 不存在、隊友（含自己）或已被擊敗
	RejectCooldown       RejectReason = "cooldown"       // 劍技冷卻中
	RejectNoSP           RejectReason = "no_sp"          // SP 不足
	RejectUnavailable    RejectReason = "unavailable"    // 行動者不能使用這個防禦動作
	RejectNotBlocking    RejectReason = "not_blocking"   // 沒有生效中的格擋架勢
	RejectUnknownItem    RejectReason = "unknown_item"   // 行動者沒有帶這種道具
	RejectNoItem         RejectReason = "no_item"        // 道具已用完
)

// Event 是引擎輸出的結構化事件；與事件種類無關的欄位為零值。
type Event struct {
	Tick     Tick
	Kind     EventKind
	ActorID  string
	TargetID string
	Command  CommandKind
	SkillID  string
	ItemID   string // 只用於使用道具的事件
	Healed   int    // 道具實際回復的 HP
	Reason   RejectReason
	Damage   int
	Critical bool
	Weakness bool
	Blocked  bool // 命中被格擋減傷
	Switch   bool // 命中享有切換加成
	TargetHP int  // 命中或道具生效後目標的 HP；起身事件為起身後的 HP
	// 以下只用於攻擊與道具的 EventActionStarted。
	ImpactTick Tick   // 第一段判定或道具生效的 tick
	Telegraph  string // 預兆文字
	Mode       Mode   // 只用於 EventModeChanged
	Team       string // 只用於 EventBattleEnded，同歸於盡時為空
	Phase      int    // 只用於 EventPhaseChanged，進入的階段（從 1 起算）
	Line       string // 只用於 EventPhaseChanged 與 EventEnraged 的台詞
	Part       string // 被破壞的部位名稱：EventPartBroken，以及部位破壞引發的 EventSummoned
	// Status 只用於狀態異常事件，Cause 只用於 EventStatusEnded。
	Status content.Status
	Cause  StatusCause
	// Combo 表示 EventActionStarted 是接續連擊。
	Combo bool
	// MonsterID 只用於 EventSummoned，是被召喚的怪物的資料 ID。
	MonsterID string
	// Floor 只用於 EventStageStarted。
	Floor int
	// StageEventID 只用於 EventStage，是關卡間事件的資料 ID。
	StageEventID string
}
