// 聊天、好友與邀請。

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
  /** 只有好友才有線上狀態；unknown 只有靜態版會出現。 */
  status?: "offline" | "town" | "party" | "run" | "unknown";
  /** 靜態版的好友碼，用來指定對象；還沒連上過的對象 name 為空。 */
  code?: string;
}

export interface FriendList {
  friends: Friend[];
  incoming: Friend[];
  outgoing: Friend[];
  max_friends: number;
  /** 靜態版：自己的好友碼。 */
  code?: string;
}

/** friend.invitation，欄位定義以 internal/party/invite.go 為準。 */
export interface Invitation {
  name: string;
  code: string;
  floor: number;
}

/** /api/leaderboard 的一位隊員，欄位定義以 internal/account/leaderboard_http.go 為準。 */
export interface RankMember {
  name: string;
  /** 目前掛上的稱號，沒有時省略。 */
  title?: string;
  /** 結束當下的主手武器名稱；碎裂或徒手時是拳頭。 */
  weapon: string;
  /** 武器種類，徒手時省略。 */
  weapon_kind?: string;
}

/** 排行榜的一列：一個角色與它的最佳一趟。關都是全塔序號。 */
export interface RankEntry {
  rank: number;
  name: string;
  title?: string;
  level: number;
  /** 自己的角色。 */
  self: boolean;
  /** 這一趟通過的最高關。 */
  floor: number;
  start_floor: number;
  /** 全滅時是倒下的關。 */
  end_floor: number;
  wiped: boolean;
  /** ISO 8601 時間。 */
  ended_at: string;
  members: RankMember[];
}

export interface Leaderboard {
  entries: RankEntry[];
  /** BOSS 關首殺紀錄，依關卡由高到低。 */
  first_clears: FirstClear[];
}

/** 一個 BOSS 關第一支通過的隊伍。 */
export interface FirstClear {
  /** 全塔序號。 */
  floor: number;
  /** ISO 8601 時間。 */
  cleared_at: string;
  /** 自己在這支隊伍裡。 */
  self: boolean;
  members: RankMember[];
}
