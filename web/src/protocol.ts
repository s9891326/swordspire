// 伺服器訊息格式，欄位定義以 internal/battle/message.go 為準。

export interface Option {
  id: string;
  name: string;
}

/** GET /api/battle/options 的回應。 */
export interface Catalog {
  weapons: Option[];
  styles: Option[];
  tick_ms: number;
  /** 自動補給可選的 HP 百分比門檻，不含「關閉」。 */
  refill_percents: number[];
  /** 塔的結構；畫面用它把全塔序號換算成層與關。 */
  tower: { layers: number; stages_per_layer: number; boss_every: number; layer_info?: { name: string; description: string }[] };
  /** 整備點「連續推進」最多打的關數。 */
  advance_stages: number;
  /** 所有可能當起始關的關卡資訊。 */
  start_stages: StagePreview[];
  /** 開放中的限時活動魔王；活動期間外省略。 */
  event?: StagePreview;
}

/** 一關開打前的資訊，欄位定義以 internal/battle/preview.go 為準。 */
export interface StagePreview {
  /** 全塔序號。 */
  floor: number;
  boss: boolean;
  monsters: { name: string; count: number; weaknesses: ("slash" | "pierce" | "blunt")[]; drops: string[] }[];
}

export type Slot = "main_hand" | "off_hand" | "body" | "accessory_1" | "accessory_2";

/** 角色持有的一件裝備。 */
export interface Equipment {
  id: number;
  item: Option;
  kind: "main_hand" | "off_hand" | "body" | "accessory";
  /** 空字串代表在背包。 */
  slot: Slot | "";
  attack: number;
  defense: number;
  strength: number;
  agility: number;
  /** 品質百分比，標準為 100；舊資料沒有這個欄位。 */
  quality?: number;
  enhance: number;
  /** 依序每一級選的強化方向 ID；舊資料沒有這個欄位。 */
  enhance_steps?: string[];
  /** 命名鑄劍的名字與各屬性百分比；其他裝備沒有這個欄位。 */
  forged?: { name: string; attack_pct: number; strength_pct: number; agility_pct: number };
  /** 商店收購價，0 代表不收購。 */
  sell_price: number;
  /** 已鎖定：不能賣出或分解。舊資料沒有這個欄位。 */
  locked?: boolean;
  /** 稀有度；舊資料沒有這個欄位時視為普通。 */
  rarity?: "common" | "fine" | "rare" | "epic" | "legendary";
  /** 飾品特效說明。 */
  effects?: string[];
  /** 分解可拆回的素材；依目前耐久折算，耐久低的武器可能是空的。 */
  salvage?: { item: Option; quantity: number }[];
  /** 可以分解；舊資料沒有這個欄位時以 salvage 是否為空判斷。 */
  can_salvage?: boolean;
  /** 主手武器的耐久；其他裝備沒有。 */
  durability?: Durability;
}

/** 武器的耐久；low 表示低於警告門檻。 */
export interface Durability {
  current: number;
  max: number;
  low: boolean;
}

/** /api/character 的回應，欄位定義以 internal/account/character_http.go 為準。 */
export interface Character {
  name: string;
  weapon: Option;
  level: number;
  exp: number;
  /** 0 代表已滿級。 */
  exp_next: number;
  unspent_points: number;
  vitality: number;
  spirit: number;
  luck: number;
  hp: number;
  sp: number;
  attack: number;
  defense: number;
  strength: number;
  agility: number;
  coins: number;
  items: (Option & { kind: "material" | "consumable"; description?: string; quantity: number; sell_price: number; locked?: boolean; stats?: string[] })[];
  equipment: Equipment[];
  proficiency: number;
  /** 主手空著（武器碎裂後）：以拳頭出戰，沒有劍技。 */
  unarmed?: boolean;
  /** 鍛造熟練度；舊資料沒有這個欄位。 */
  forging?: number;
  /** equipped 是已放進劍技欄。 */
  skills: (Option & { unlock_at: number; unlocked: boolean; equipped: boolean; info: MoveInfo })[];
  /** 目前武器普通攻擊的說明。 */
  basic_attack: MoveInfo;
  /** 劍技欄位數。 */
  skill_slots: number;
  /** 各能力值的效果說明，由伺服器依遊戲數值產生。 */
  attribute_help: Record<"strength" | "agility" | "vitality" | "spirit" | "luck", string>;
  /** 由能力值與武器換算出的暴擊率、功速、招架與閃避等數值，由伺服器計算。 */
  /** 可選的起始關（全塔序號，遞增），第 1 關一定有。 */
  start_floors?: number[];
  derived?: { name: string; value: string; cap: string; note: string }[];
  /** 各武器的熟練度，包含沒有練過的武器。 */
  proficiencies: { weapon: Option; points: number }[];
  record: CharacterRecord;
  /** 剛開放、還沒通過任何一關的新層第 1 關（全塔序號）；0 代表沒有。 */
  new_layer_stage: number;
}

/** 一個招式的說明卡；文字與數值都由伺服器產生。 */
export interface MoveInfo {
  id: string;
  name: string;
  description: string;
  lines: string[];
}

/** 角色累積的戰鬥紀錄。 */
export interface CharacterRecord {
  clears: number;
  wipes: number;
  /** 通過的最高關（全塔序號）；0 代表還沒通過任何一關。 */
  highest_floor: number;
  damage: number;
  taken: number;
  parries: number;
  switches: number;
}

/** 一位角色整趟的戰後統計。 */
export interface Stat {
  id: string;
  name: string;
  damage: number;
  parries: number;
  taken: number;
  switches: number;
}

export interface Act {
  skill_id?: string;
  name: string;
  telegraph?: string;
  /** 範圍攻擊沒有目標。 */
  target_id?: string;
  impact_tick: number;
}

/** 怪物最近一次有判定結果的攻擊。 */
export interface Strike {
  name: string;
  /** 打到多名目標時省略。 */
  target_id?: string;
  damage: number;
  /** 只要有一段命中就是 hit。 */
  outcome: "hit" | "parried" | "dodged";
}

export interface Fighter {
  id: string;
  name: string;
  team: string;
  hp: number;
  max_hp: number;
  sp: number;
  max_sp: number;
  phase: string;
  mode?: string;
  /** 目前的狀態異常名稱；沒有時省略。 */
  statuses?: string[];
  action?: Act;
  /** 怪物可破壞的部位；沒有部位時省略。 */
  parts?: Part[];
  /** 怪物在這一關最近一次攻擊的結果；還沒出手時省略。 */
  strike?: Strike;
  /** 玩家角色的主手武器與耐久；沒有耐久資料時省略。 */
  weapon?: WeaponView;
  /** 玩家角色的等級；沒有資料時省略。 */
  level?: number;
}

/** 戰鬥中與整備點顯示的主手武器；broken 代表武器已碎裂，徒手戰鬥。 */
export interface WeaponView {
  name: string;
  /** 武器種類（例如細劍、雙手斧）；徒手時省略。 */
  kind?: string;
  durability: number;
  max_durability: number;
  low: boolean;
  broken?: boolean;
}

export interface Part {
  id: string;
  name: string;
  /** 破壞後為 0。 */
  hp: number;
  max_hp: number;
  broken: boolean;
}


export type Category = "ally" | "enemy" | "warning" | "system";

export type LineTag =
  | "telegraph"
  | "parry"
  | "dodge"
  | "interrupt"
  | "broken"
  | "switch"
  | "critical"
  | "defeated"
  | "revived"
  | "phase"
  | "enrage"
  | "weapon"
  | "clear"
  | "wipe"
  | "stage";

export interface Line {
  seq: number;
  tick: number;
  category: Category;
  text: string;
  /** 結構化標記；沒有時省略。 */
  tags?: LineTag[];
  /** 傷害數字在 text 中的起點與長度；沒有傷害時省略（起點為 0 時也省略起點）。 */
  damage_at?: number;
  damage_len?: number;
  /** 這行提到的招式，以及招式名稱各次出現的起點與長度；沒有提到時省略。 */
  move_id?: string;
  move_at?: number[];
  move_len?: number;
}

export interface Update {
  /** fight 是關卡進行中，rest 是整備點，over 是這趟結束。 */
  phase: "fight" | "rest" | "over";
  floor: number;
  tick: number;
  /** 這趟結束（回城或全滅）。 */
  ended: boolean;
  /** 只在 ended 時有意義：true 是回城，false 是全滅。 */
  victory: boolean;
  /** 連續推進進行中；只在 phase 是 fight 時出現。 */
  advancing?: boolean;
  fighters: Fighter[];
  lines: Line[];
  /** 分出勝負後附上。 */
  settlement?: Settlement;
  /** 全隊整趟的戰後統計，這趟結束後附上。 */
  stats?: Stat[];
}

/** 戰鬥結束後角色取得與變化的內容。 */
export interface Settlement {
  /** false 代表保存失敗，其他欄位沒有意義。 */
  saved: boolean;
  exp: number;
  coins: number;
  items: { name: string; quantity: number }[];
  /** 這場消耗的道具。 */
  used: { name: string; quantity: number }[];
  proficiency: number;
  /** 鍛造熟練度；舊資料沒有這個欄位。 */
  forging?: number;
  level: number;
  levels_gained: number;
  points_gained: number;
  unlocked: string[];
  /** 這次碎裂的武器名稱。 */
  broken?: string[];
  /** 全滅時失去的本趟晶幣與素材。 */
  lost_coins?: number;
  lost_items?: { name: string; quantity: number }[];
}

export interface Snapshot extends Update {
  style: string;
  styles: Option[];
  /** 自己角色的 ID。 */
  you: string;
}

export type BattleMode = "attack" | "defend";

/** party.state 中的隊伍，欄位定義以 internal/party/party.go 為準。 */
export interface Party {
  code: string;
  /** 隊長設定的隊伍名稱與簡介。 */
  name: string;
  description: string;
  public: boolean;
  floor: number;
  /** 全員都解鎖、可選的起始關（全塔序號）。 */
  floors: number[];
  /** 自己的成員 ID。 */
  you: string;
  /** 戰鬥中只能轉移隊長與離開。 */
  in_battle: boolean;
  members: {
    id: string;
    name: string;
    level: number;
    weapon: string;
    mode: BattleMode;
    leader: boolean;
    offline: boolean;
  }[];
}

export interface PartyState {
  party: Party | null;
  reason?: "left" | "kicked" | "departed" | "returned";
}

export interface PartySummary {
  code: string;
  name: string;
  description: string;
  floor: number;
  leader: string;
  members: number;
  max: number;
}

/** chat.messages，欄位定義以 internal/party/chat.go 為準。 */
export interface Chat {
  /** true 是隊伍的近期訊息，取代手上的內容；false 是新訊息。 */
  history: boolean;
  messages: ChatMessage[];
}

export interface ChatMessage {
  seq: number;
  member_id: string;
  name: string;
  /** 未跳脫的純文字，只能以 textContent 顯示。 */
  text: string;
}

/** /api/friends 的一個角色，欄位定義以 internal/account/friend_http.go 為準。 */
export interface Friend {
  name: string;
  level: number;
  /** 武器名稱。 */
  weapon: string;
  /** 只有好友才有線上狀態。 */
  status?: "offline" | "town" | "party" | "run";
}

export interface FriendList {
  friends: Friend[];
  incoming: Friend[];
  outgoing: Friend[];
  max_friends: number;
}

/** friend.invitation，欄位定義以 internal/party/invite.go 為準。 */
export interface Invitation {
  name: string;
  code: string;
  floor: number;
}

export type ServerMessage =
  | { type: "friend.invitation"; data: Invitation }
  | { type: "friend.invited"; data: { name: string; created?: boolean } }
  | { type: "friend.changed"; data: Record<string, never> }
  | { type: "chat.messages"; data: Chat }
  | { type: "party.state"; data: PartyState }
  | { type: "party.list"; data: { floor: number; parties: PartySummary[] } }
  | { type: "battle.snapshot"; data: Snapshot }
  | { type: "battle.events"; data: Update }
  | { type: "run.intermission"; data: Intermission }
  | { type: "error"; seq?: number; data: { code: string; message: string } };

/** /api/shop 的一項販售道具。 */
export interface ShopItem extends Option {
  kind: "material" | "consumable" | "equipment";
  /** 裝備的部位。 */
  slot?: Equipment["kind"];
  price: number;
  /** 屬性說明；素材沒有。 */
  stats?: string[];
}

/** run.intermission：進入整備點時的收穫，欄位定義以 internal/battle/message.go 為準。 */
export interface Intermission {
  /** 剛打完的關（全塔序號）。 */
  cleared: number;
  /** 繼續時的關。 */
  next: number; // 0 代表已到本層最後一關，只能回城
  /** 隊長可以按繼續的 tick，與 battle.events 的 tick 同一時鐘。 */
  continue_at: number;
  /** 這一關已入帳的經驗等；伺服器沒有保存時省略。 */
  gained?: Settlement;
  /** 本趟尚未帶回城鎮的收穫。 */
  haul: { coins: number; items: { name: string; quantity: number }[] };
  /** 進整備點前遇到的關卡間事件；沒有時省略。 */
  event?: StageEvent;
  /** 自己剩下的回復藥水。 */
  potions: number;
  /** 下一關的資訊；已到本層最後一關時省略。 */
  upcoming?: StagePreview;
  /** 剛開放的新層第 1 關。 */
  opened?: StagePreview;
  /** 停在這個整備點的連續推進彙總；此時 gained 是推進期間的合計。 */
  advance?: AdvanceSummary;
  /** 自己的主手、副手與背包裡可換的武器；沒有裝備資料時省略。 */
  gear?: GearView;
}

/** 整備點可換上的主手武器或副手。 */
export interface Spare {
  equipment_id: number;
  name: string;
  slot: "main_hand" | "off_hand";
  weapon: string;
  attack: number;
  defense: number;
  durability: number;
  max_durability: number;
}

export interface GearView {
  weapon: WeaponView;
  off_hand?: string;
  spares: Spare[];
}

export interface AdvanceSummary {
  stages: number;
  reason: "done" | "boss" | "top" | "low_hp" | "timeout" | "weapon";
  /** 期間增加的本趟收穫。 */
  coins: number;
  items: { name: string; quantity: number }[];
}

/** 關卡間事件對自己的影響。 */
export interface StageEvent {
  name: string;
  kind: "chest" | "spring" | "trap";
  line: string;
  coins: number;
  items: { name: string; quantity: number }[];
  /** HP / SP 的實際變化，陷阱的 HP 是負值。 */
  hp: number;
  sp: number;
}

/** /api/quests 的一個任務，欄位定義以 internal/account/quest_http.go 為準。 */
export interface Quest {
  id: string;
  name: string;
  category: "guide" | "hunt" | "gather" | "craft";
  description: string;
  state: "locked" | "active" | "ready" | "done";
  /** target 是顯示名稱，不限目標時為空字串。 */
  goal: { type: "kill" | "floor" | "allocate" | "craft" | "deliver"; target: string; count: number; progress: number };
  reward: { exp: number; coins: number; items: { item: Option; quantity: number }[] };
}

/** /api/recipes 的一條配方，欄位定義以 internal/account/craft_http.go 為準。 */
export interface Recipe {
  id: string;
  /** 產物。 */
  item: Option;
  kind: "material" | "consumable" | "equipment";
  slot?: Equipment["kind"];
  rarity: "common" | "fine" | "rare" | "epic" | "legendary";
  /** 每次製作的產出數量。 */
  quantity: number;
  coins: number;
  materials: { item: Option; quantity: number; owned: number }[];
  /** 只有防具與飾品有；min 已含鍛造熟練度的加成，base_min 是配方原本的下限。 */
  quality?: { min: number; max: number; base_min: number };
  /** 主手武器：製作時要取名，能力值由名字、日期與隨機共同決定。 */
  named: boolean;
  can_craft: boolean;
  /** 產物的基礎屬性說明。 */
  stats?: string[];
}

/** 命名鑄劍的規則。 */
export interface Naming {
  max_length: number;
  min_percent: number;
  max_percent: number;
}

export interface Recipes {
  forging: number;
  naming: Naming;
  recipes: Recipe[];
}

/** /api/enhance 的強化方向，欄位定義以 internal/account/enhance_http.go 為準。 */
export interface EnhanceDirection {
  id: string;
  name: string;
  attack: number;
  defense: number;
  strength: number;
  agility: number;
  /** 選這個方向時成功率的減少量（0～1）。 */
  success_penalty: number;
}

export interface EnhanceRules {
  max_level: number;
  /** 第 i 項是從 +i 強化到 +(i+1) 的基礎成功率與晶幣。 */
  levels: { level: number; success: number; coins: number }[];
  boost: { item: Option; per_item: number; max_items: number; owned: number };
  directions: EnhanceDirection[];
}

/** 強化一次的結果；重送同一個請求時伺服器不會再附上。 */
export interface EnhanceOutcome {
  success: boolean;
  rate: number;
  level: number;
}
