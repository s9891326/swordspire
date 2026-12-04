// 城鎮的強化頁面。
import { equipmentName } from "./character.ts";
import { byId, make } from "./dom.ts";
import { directionText, percent, successRate, weapons } from "./enhance.ts";
import type { Character, EnhanceRules } from "./protocol.ts";

export type EnhanceAction = (equipmentId: number, direction: string, boosters: number) => void;

/** 畫出強化頁：每把武器一列，選方向與輔助素材後顯示預估成功率。 */
export function renderEnhance(rules: EnhanceRules | null, c: Character, busy: boolean, onEnhance: EnhanceAction): void {
  const list = byId("enhance-list");
  const gear = weapons(c);
  byId("enhance-status").textContent = rules
    ? `持有晶幣 ${c.coins}・${rules.boost.item.name} ${rules.boost.owned}（每個 +${percent(rules.boost.per_item)} 成功率，最多 ${rules.boost.max_items} 個）・失敗降 1 級，不會損毀`
    : `持有晶幣 ${c.coins}`;
  if (!rules || gear.length === 0) {
    list.replaceChildren(make("li", "empty", rules ? "沒有可強化的武器" : "讀取強化規則中…"));
    return;
  }
  list.replaceChildren(
    ...gear.map((weapon) => {
      const item = make("li", "equipment", "");
      const label = make("span", "", `${equipmentName(weapon)} +${weapon.enhance}`);
      const next = rules.levels[weapon.enhance];
      const summary = make("small", "recipe-cost", "");
      label.append(summary);
      item.append(label);
      if (!next) {
        summary.textContent = `已達最高等級 +${rules.max_level}`;
        return item;
      }
      const direction = document.createElement("select");
      direction.setAttribute("aria-label", "強化方向");
      for (const d of rules.directions) direction.append(new Option(`${d.name}（${directionText(d)}）`, d.id));
      const boosters = document.createElement("select");
      boosters.setAttribute("aria-label", "輔助素材數量");
      const most = Math.min(rules.boost.max_items, rules.boost.owned);
      for (let n = 0; n <= most; n++) boosters.append(new Option(`${rules.boost.item.name} ×${n}`, String(n)));
      const button = document.createElement("button");
      button.type = "button";
      const refresh = (): void => {
        const d = rules.directions.find((x) => x.id === direction.value) ?? rules.directions[0];
        if (!d) return;
        const rate = successRate(rules, weapon.enhance, d, Number(boosters.value)) ?? 0;
        summary.textContent = `強化到 +${weapon.enhance + 1}：成功率 ${percent(rate)}・${next.coins} 晶幣`;
        button.disabled = busy || c.coins < next.coins;
      };
      direction.addEventListener("change", refresh);
      boosters.addEventListener("change", refresh);
      button.textContent = "強化";
      button.addEventListener("click", () => onEnhance(weapon.id, direction.value, Number(boosters.value)));
      refresh();
      item.append(direction, boosters, button);
      return item;
    }),
  );
}
