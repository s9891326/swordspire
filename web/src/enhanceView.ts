// 城鎮工坊的武器強化。
import { equipmentDetails, equipmentTitle, placeName } from "./character.ts";
import { actionButton, byId, card, fillCards, make, setReason } from "./dom.ts";
import { directionText, enhanceCost, percent, successRate, weapons } from "./enhance.ts";
import type { Character, EnhanceRules, Equipment } from "./protocol.ts";

export type EnhanceAction = (equipmentId: number, direction: string, boosters: number) => void;

/** 畫出強化卡片：每把武器一張，選方向與輔助素材後顯示預估成功率與花費。 */
export function renderEnhance(rules: EnhanceRules | null, c: Character, busy: boolean, onEnhance: EnhanceAction): void {
  byId("enhance-status").textContent = rules
    ? `${rules.boost.item.name}：每個 +${percent(rules.boost.per_item)} 成功率，最多 ${rules.boost.max_items} 個。失敗降 1 級，不會損毀。`
    : "";
  const cards = rules ? weapons(c).map((weapon) => enhanceCard(rules, weapon, c.coins, busy, onEnhance)) : [];
  fillCards("enhance-list", cards, rules ? "沒有可強化的武器" : "讀取強化規則中…");
}

function enhanceCard(rules: EnhanceRules, weapon: Equipment, coins: number, busy: boolean, onEnhance: EnhanceAction): HTMLElement {
  const direction = document.createElement("select");
  direction.setAttribute("aria-label", "強化方向");
  for (const d of rules.directions) direction.append(new Option(`${d.name}（${directionText(d)}）`, d.id));
  const boosters = document.createElement("select");
  boosters.setAttribute("aria-label", "輔助素材數量");
  const most = Math.min(rules.boost.max_items, rules.boost.owned);
  for (let n = 0; n <= most; n++) boosters.append(new Option(`${rules.boost.item.name} ×${n}`, String(n)));
  const button = actionButton("強化", () => onEnhance(weapon.id, direction.value, Number(boosters.value)));
  const maxed = !rules.levels[weapon.enhance];
  const item = card(
    `${equipmentTitle(weapon)}（${placeName(weapon)}）`,
    [equipmentDetails(weapon).join("・")],
    maxed ? [button] : [direction, boosters, button],
  );
  const chance = make("small", "card-detail");
  const cost = make("small", "card-detail");
  button.parentElement?.before(chance, cost);
  const refresh = (): void => {
    const d = rules.directions.find((x) => x.id === direction.value) ?? rules.directions[0];
    const rate = d ? successRate(rules, weapon.enhance, d, Number(boosters.value)) : null;
    chance.textContent = rate === null ? "" : `強化到 +${weapon.enhance + 1}：成功率 ${percent(rate)}`;
    const spend = enhanceCost(rules, weapon.enhance, coins, Number(boosters.value));
    cost.textContent = spend.text;
    setReason(item, spend.reason);
    button.disabled = busy || spend.reason !== "";
  };
  direction.addEventListener("change", refresh);
  boosters.addEventListener("change", refresh);
  refresh();
  return item;
}
