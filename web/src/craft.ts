// 製作 API 與顯示文字：不碰 DOM，供單元測試。材料、品質範圍與可否製作一律由伺服器判定。
import { post } from "./character.ts";
import type { Character, Recipe, Recipes } from "./protocol.ts";

/** 配方列表與角色的鍛造熟練度；品質範圍已含熟練度加成。 */
export async function fetchRecipes(): Promise<Recipes> {
  const response = await fetch("/api/recipes");
  const body = (await response.json().catch(() => ({}))) as Partial<Recipes> & { message?: string };
  if (!response.ok || !body.recipes) throw new Error(body.message ?? "無法連到伺服器");
  return body as Recipes;
}

export function craft(recipeId: string, quantity: number, requestId: string): Promise<Character> {
  return post("/api/craft", { request_id: requestId, recipe_id: recipeId, quantity });
}

export interface CraftRow {
  /** 配方 ID。 */
  key: string;
  text: string;
  /** 素材與晶幣的需求說明。 */
  cost: string;
  canCraft: boolean;
}

/** 品質範圍的文字；熟練度提高了下限時一併標出原本的下限。 */
export function qualityText(q: NonNullable<Recipe["quality"]>): string {
  const raised = q.min > q.base_min ? `（熟練度＋${q.min - q.base_min}）` : "";
  return `品質 ${q.min}%～${q.max}%${raised}`;
}

/** 配方列表：沒有足夠素材與晶幣的列出但不可製作。 */
export function craftRows(recipes: Recipe[]): CraftRow[] {
  return recipes.map((r) => {
    const output = r.quantity > 1 ? `${r.item.name} ×${r.quantity}` : r.item.name;
    const quality = r.quality ? `・${qualityText(r.quality)}` : "";
    const materials = r.materials.map((m) => `${m.item.name} ${m.owned}/${m.quantity}`);
    return {
      key: r.id,
      text: `${output}${quality}`,
      cost: [...materials, `${r.coins} 晶幣`].join("、"),
      canCraft: r.can_craft,
    };
  });
}
