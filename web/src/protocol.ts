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
  enhance: number;
  durability: number;
  max_durability: number;
  /** 商店收購價，0 代表不收購。 */
  sell_price: number;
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
  hp: number;
  sp: number;
  attack: number;
  defense: number;
  strength: number;
  agility: number;
  coins: number;
  items: (Option & { kind: "material" | "consumable"; quantity: number; sell_price: number })[];
  equipment: Equipment[];
  proficiency: number;
  skills: (Option & { unlock_at: number; unlocked: boolean })[];
}

export interface Act {
  skill_id?: string;
  name: string;
  telegraph?: string;
  /** 範圍攻擊沒有目標。 */
  target_id?: string;
  impact_tick: number;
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
  action?: Act;
}

export type Category = "ally" | "enemy" | "warning" | "system";

export interface Line {
  seq: number;
  tick: number;
  category: Category;
  text: string;
}

export interface Update {
  tick: number;
  ended: boolean;
  victory: boolean;
  fighters: Fighter[];
  lines: Line[];
  /** 分出勝負後附上。 */
  settlement?: Settlement;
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
  level: number;
  levels_gained: number;
  points_gained: number;
  unlocked: string[];
}

export interface Snapshot extends Update {
  style: string;
  styles: Option[];
  floor: number;
  /** 自己角色的 ID。 */
  you: string;
}

export type BattleMode = "attack" | "defend";

/** party.state 中的隊伍，欄位定義以 internal/party/party.go 為準。 */
export interface Party {
  code: string;
  public: boolean;
  floor: number;
  /** 全員都解鎖、可選的起始層。 */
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
    ready: boolean;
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

export type ServerMessage =
  | { type: "chat.messages"; data: Chat }
  | { type: "party.state"; data: PartyState }
  | { type: "party.list"; data: { floor: number; parties: PartySummary[] } }
  | { type: "battle.snapshot"; data: Snapshot }
  | { type: "battle.events"; data: Update }
  | { type: "error"; seq?: number; data: { code: string; message: string } };

/** /api/shop 的一項販售道具。 */
export interface ShopItem extends Option {
  kind: "material" | "consumable" | "equipment";
  /** 裝備的部位。 */
  slot?: Equipment["kind"];
  price: number;
}
