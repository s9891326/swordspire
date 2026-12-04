// 大廳的角色狀態。
import { equipmentRows, itemsText, levelText, loadoutTitle, profileSections, skillRows } from "./character.ts";
import { byId, make } from "./dom.ts";
import type { Character, Slot } from "./protocol.ts";

export interface SheetActions {
  equip(id: number, slot: Slot | ""): void;
  loadout(skills: string[]): void;
  dismantle(id: number): void;
}

export function renderSheet(c: Character, actions: SheetActions): void {
  byId("sheet-name").textContent = `${c.name}（${c.weapon.name}）`;
  byId("sheet-level").textContent = levelText(c);
  byId("sheet-stats").textContent = `HP ${c.hp}・SP ${c.sp}・武器攻擊力 ${c.attack}・防禦 ${c.defense}`;
  byId("sheet-strength").textContent = `力量 ${c.strength}`;
  byId("sheet-agility").textContent = `敏捷 ${c.agility}`;
  byId("sheet-vitality").textContent = `體力 ${c.vitality}`;
  byId("sheet-spirit").textContent = `精神 ${c.spirit}`;
  byId("sheet-luck").textContent = `幸運 ${c.luck}`;
  byId("sheet-points").textContent = `未分配屬性點 ${c.unspent_points}`;
  byId("sheet-loadout").textContent = loadoutTitle(c);
  byId("sheet-skills").replaceChildren(
    ...skillRows(c).map((row) => {
      const item = make("li", row.locked ? "skill locked" : "skill", "");
      item.append(make("span", "", row.text));
      const action = row.action;
      if (action) item.append(actionButton(action.label, () => actions.loadout(action.skills), action.disabled));
      return item;
    }),
  );
  byId("town-profile").replaceChildren(
    ...profileSections(c).flatMap((section) => {
      const list = make("ul", "profile", "");
      list.setAttribute("aria-label", section.title);
      list.append(...section.lines.map((line) => make("li", "", line)));
      return [make("h2", "", section.title), list];
    }),
  );
  byId("sheet-items").textContent = itemsText(c);
  byId("sheet-equipment").replaceChildren(
    ...equipmentRows(c).map((row) => {
      const item = make("li", "equipment", "");
      item.append(make("span", "", row.text));
      for (const action of row.actions) {
        item.append(actionButton(action.label, () => actions.equip(row.id, action.slot)));
      }
      if (row.dismantle) item.append(actionButton("分解", () => actions.dismantle(row.id)));
      return item;
    }),
  );
}

function actionButton(label: string, onClick: () => void, disabled = false): HTMLButtonElement {
  const button = document.createElement("button");
  button.textContent = label;
  button.type = "button";
  button.disabled = disabled;
  button.addEventListener("click", onClick);
  return button;
}
