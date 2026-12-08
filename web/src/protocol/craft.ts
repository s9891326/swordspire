// 製作與強化。

import type { Option } from "./catalog.ts";
import type { Equipment } from "./character.ts";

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
