// 製作 API 與顯示文字：不碰 DOM，供單元測試。材料、品質範圍與可否製作一律由伺服器判定。
import { kindNames, post, rarityNames } from "./character.ts";
import type { Character, Equipment, Naming, Recipe, Recipes } from "./protocol.ts";
import { request } from "./transport.ts";
import { unreachable } from "./edition.ts";

/** 配方列表與角色的鍛造熟練度；品質範圍已含熟練度加成。 */
export async function fetchRecipes(): Promise<Recipes> {
  const response = await request("/api/recipes");
  const body = (await response.json().catch(() => ({}))) as Partial<Recipes> & { message?: string };
  if (!response.ok || !body.recipes) throw new Error(body.message ?? unreachable);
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
  title: string;
  details: string[];
  canCraft: boolean;
  /** 不能製作的原因；可製作時是空字串。 */
  shortage: string;
  /** 武器配方：製作時要取名。 */
  named: boolean;
}

/** 按鈕停用的原因：材料或晶幣不足，或武器還沒取名；可以按時是空字串。 */
export function craftReason(row: CraftRow, name: string): string {
  if (!row.canCraft) return row.shortage;
  return row.named && name.trim() === "" ? "請先輸入武器名稱" : "";
}

/** 品質範圍的文字；熟練度提高了下限時一併標出原本的下限。 */
export function qualityText(q: NonNullable<Recipe["quality"]>): string {
  const raised = q.min > q.base_min ? `（熟練度＋${q.min - q.base_min}）` : "";
  return `品質 ${q.min}%～${q.max}%${raised}`;
}

/** 命名鑄劍的說明。 */
export function namingText(n: Naming): string {
  return `武器取名 1～${n.max_length} 個中文字、英文字母或數字；攻擊、力量、敏捷各為 ${n.min_percent}%～${n.max_percent}%，由名字、日期與隨機共同決定`;
}

/** 配方列表：沒有足夠素材與晶幣的列出但不可製作。 */
export function craftRows(recipes: Recipe[], coins: number): CraftRow[] {
  return recipes.map((r) => {
    const output = r.quantity > 1 ? `${r.item.name} ×${r.quantity}` : r.item.name;
    const grade = r.rarity !== "common" ? `【${rarityNames[r.rarity]}】` : "";
    const quality = r.named ? "命名鑄造" : r.quality ? qualityText(r.quality) : "";
    const stats = r.stats?.length ? [`${r.kind === "equipment" ? "基礎：" : ""}${r.stats.join("・")}`] : [];
    const needs = [
      ...r.materials.map((m) => ({ name: m.item.name, owned: m.owned, need: m.quantity })),
      { name: "晶幣", owned: coins, need: r.coins },
    ];
    const missing = needs.filter((n) => n.owned < n.need).map((n) => `${n.name} ${n.need - n.owned}`);
    const shortage = missing.length > 0 ? `還缺 ${missing.join("、")}` : "目前無法製作";
    return {
      key: r.id,
      title: `${grade}${output}`,
      details: [
        [kindNames[r.kind], quality].filter(Boolean).join("・"),
        ...stats,
        `材料（持有／需要）：${needs.map((n) => `${n.name} ${n.owned}／${n.need}`).join("、")}`,
      ],
      canCraft: r.can_craft,
      shortage: r.can_craft ? "" : shortage,
      named: r.named,
    };
  });
}
