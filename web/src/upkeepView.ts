// 城鎮的修理與分解頁面。
import { byId, make } from "./dom.ts";
import type { Character } from "./protocol.ts";
import { damaged, durabilityText, repairAllCost, salvageText } from "./upkeep.ts";

export interface UpkeepActions {
  /** equipmentId 為 0 代表全部修理。 */
  repair(equipmentId: number): void;
  dismantle(equipmentId: number): void;
}

/** 畫出修理頁：每件裝備一列，可單件修理，背包裡的裝備可分解。 */
export function renderUpkeep(c: Character, busy: boolean, actions: UpkeepActions): void {
  const worn = damaged(c);
  const total = repairAllCost(c);
  byId("upkeep-status").textContent = `持有晶幣 ${c.coins}・全滅時身上裝備會額外損耗耐久・耐久歸零的武器攻擊力減半`;
  const all = byId("upkeep-all") as HTMLButtonElement;
  all.textContent = worn.length > 0 ? `全部修理（${total} 晶幣）` : "沒有需要修理的裝備";
  all.disabled = busy || worn.length === 0 || c.coins < total;
  all.onclick = () => actions.repair(0);

  const list = byId("upkeep-list");
  if (c.equipment.length === 0) {
    list.replaceChildren(make("li", "empty", "沒有裝備"));
    return;
  }
  list.replaceChildren(
    ...c.equipment.map((e) => {
      const item = make("li", "equipment", "");
      const label = make("span", "", `${e.slot === "" ? "" : "【穿戴中】"}${e.item.name} +${e.enhance}`);
      const back = salvageText(e);
      label.append(make("small", "recipe-cost", `${durabilityText(e)}${back ? `・分解可得 ${back}` : ""}`));
      item.append(label);
      const fix = document.createElement("button");
      fix.type = "button";
      fix.textContent = e.repair_cost > 0 ? `修理（${e.repair_cost} 晶幣）` : "完好";
      fix.disabled = busy || !(e.repair_cost > 0) || c.coins < e.repair_cost;
      fix.addEventListener("click", () => actions.repair(e.id));
      item.append(fix);
      if (back && e.slot === "") {
        const take = document.createElement("button");
        take.type = "button";
        take.textContent = "分解";
        take.disabled = busy;
        take.addEventListener("click", () => actions.dismantle(e.id));
        item.append(take);
      }
      return item;
    }),
  );
}
