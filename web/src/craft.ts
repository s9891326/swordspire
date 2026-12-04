// 製作 API 與顯示文字：不碰 DOM，供單元測試。材料、品質範圍與可否製作一律由伺服器判定。
import { post } from "./character.ts";
import type { Character, Equipment, Naming, Recipe, Recipes } from "./protocol.ts";

/** 配方列表與角色的鍛造熟練度；品質範圍已含熟練度加成。 */
export async function fetchRecipes(): Promise<Recipes> {
  const response = await fetch("/api/recipes");
  const body = (await response.json().catch(() => ({}))) as Partial<Recipes> & { message?: string };
  if (!response.ok || !body.recipes) throw new Error(body.message ?? "無法連到伺服器");
  return body as Recipes;
}

/** 製作一次；name 只用於武器配方。鑄造武器的回應多一個 forged_id。 */
export function craft(recipeId: string, requestId: string, name = ""): Promise<Character & { forged_id?: number }> {
  return post("/api/craft", { request_id: requestId, recipe_id: recipeId, quantity: 1, name }) as Promise<
    Character & { forged_id?: number }
  >;
}

/** 鑄造結果：三項能力值與百分比。 */
export function forgedText(e: Equipment): string {
  const f = e.forged;
  if (!f) return "製作完成。";
  const stats = [
    `攻擊 ${e.attack}（${f.attack_pct}%）`,
    `力量 ${e.strength}（${f.strength_pct}%）`,
    `敏捷 ${e.agility}（${f.agility_pct}%）`,
  ];
  return `鑄成「${f.name}」（${e.item.name}）：${stats.join("、")}`;
}

export interface CraftRow {
  /** 配方 ID。 */
  key: string;
  text: string;
  /** 素材與晶幣的需求說明。 */
  cost: string;
  canCraft: boolean;
  /** 武器配方：製作時要取名。 */
  named: boolean;
}

/** 品質範圍的文字；熟練度提高了下限時一併標出原本的下限。 */
export function qualityText(q: NonNullable<Recipe["quality"]>): string {
  const raised = q.min > q.base_min ? `（熟練度＋${q.min - q.base_min}）` : "";
  return `品質 ${q.min}%～${q.max}%${raised}`;
}

/** 命名鑄劍的說明。 */
export function namingText(n: Naming): string {
  return `武器取名 1～${n.max_length} 個中文字、英文字母或數字；攻擊、力量、敏捷各為 ${n.min_percent}%～${n.max_percent}%，由名字與日期決定`;
}

/** 配方列表：沒有足夠素材與晶幣的列出但不可製作。 */
export function craftRows(recipes: Recipe[]): CraftRow[] {
  return recipes.map((r) => {
    const output = r.quantity > 1 ? `${r.item.name} ×${r.quantity}` : r.item.name;
    const quality = r.named ? "・命名鑄造" : r.quality ? `・${qualityText(r.quality)}` : "";
    const materials = r.materials.map((m) => `${m.item.name} ${m.owned}/${m.quantity}`);
    return {
      key: r.id,
      text: `${output}${quality}`,
      cost: [...materials, `${r.coins} 晶幣`].join("、"),
      canCraft: r.can_craft,
      named: r.named,
    };
  });
}
