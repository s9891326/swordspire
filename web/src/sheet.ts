// 大廳的角色狀態。
import { equipmentRows, itemsText, levelText, skillText } from "./character.ts";
import { byId, make } from "./dom.ts";
import type { Character, Slot } from "./protocol.ts";

export function renderSheet(c: Character, onEquip: (id: number, slot: Slot | "") => void): void {
  byId("sheet-name").textContent = `${c.name}（${c.weapon.name}）`;
  byId("sheet-level").textContent = levelText(c);
  byId("sheet-stats").textContent = `HP ${c.hp}・SP ${c.sp}・武器攻擊力 ${c.attack}・防禦 ${c.defense}`;
  byId("sheet-strength").textContent = `力量 ${c.strength}`;
  byId("sheet-agility").textContent = `敏捷 ${c.agility}`;
  byId("sheet-points").textContent = `未分配屬性點 ${c.unspent_points}`;
  byId("sheet-skills").replaceChildren(
    ...c.skills.map((s) => make("li", s.unlocked ? "skill" : "skill locked", skillText(s, c.proficiency))),
  );
  byId("sheet-items").textContent = itemsText(c);
  byId("sheet-equipment").replaceChildren(
    ...equipmentRows(c).map((row) => {
      const item = make("li", "equipment", "");
      item.append(make("span", "", row.text));
      for (const action of row.actions) {
        const button = document.createElement("button");
        button.textContent = action.label;
        button.type = "button";
        button.addEventListener("click", () => onEquip(row.id, action.slot));
        item.append(button);
      }
      return item;
    }),
  );
}
