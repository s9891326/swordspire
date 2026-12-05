// 城鎮的角色列與「角色」分頁。
import { equipmentGroups, type EquipmentRow, itemTiles, loadoutTitle, profileSections, skillRows } from "./character.ts";
import { actionButton, byId, card, fillCards, make } from "./dom.ts";
import { moveDetail } from "./moveView.ts";
import { renderPack } from "./packView.ts";
import type { Character, Slot } from "./protocol.ts";
import { roleBar } from "./town.ts";

export interface SheetActions {
  equip(id: number, slot: Slot | ""): void;
  loadout(skills: string[]): void;
  dismantle(id: number): void;
}

export function renderSheet(c: Character, actions: SheetActions): void {
  renderRoleBar(c);
  byId("sheet-strength").textContent = `力量 ${c.strength}`;
  byId("sheet-agility").textContent = `敏捷 ${c.agility}`;
  byId("sheet-vitality").textContent = `體力 ${c.vitality}`;
  byId("sheet-spirit").textContent = `精神 ${c.spirit}`;
  byId("sheet-luck").textContent = `幸運 ${c.luck}`;
  for (const attribute of ["strength", "agility", "vitality", "spirit", "luck"] as const) {
    byId(`help-${attribute}`).textContent = c.attribute_help[attribute];
  }
  byId("sheet-points").textContent =
    c.unspent_points > 0 ? `未分配屬性點 ${c.unspent_points}` : "沒有未分配的屬性點，升級後可再分配。";
  byId("sheet-loadout").textContent = loadoutTitle(c);
  byId("sheet-defense").replaceChildren(...c.defense_help.map((line) => make("li", "", line)));
  const basic = make("li", "skill");
  basic.append(make("span", "", c.basic_attack.name), moveDetail(c.basic_attack));
  byId("sheet-skills").replaceChildren(
    basic,
    ...skillRows(c).map((row, index) => {
      const item = make("li", row.locked ? "skill locked" : "skill");
      const label = make("span", "", row.text);
      if (row.reason) label.append(make("small", "card-reason", row.reason));
      item.append(label);
      const action = row.action;
      if (action) item.append(actionButton(action.label, () => actions.loadout(action.skills), action.disabled));
      const info = c.skills[index]?.info;
      if (info) item.append(moveDetail(info));
      return item;
    }),
  );
  byId("town-profile").replaceChildren(
    ...profileSections(c).flatMap((section) => {
      const list = make("ul", "profile");
      list.setAttribute("aria-label", section.title);
      list.append(...section.lines.map((line) => make("li", "", line)));
      return [make("h3", "", section.title), list];
    }),
  );
  renderPack(itemTiles(c));
  const gear = equipmentGroups(c);
  const gearCard = (row: EquipmentRow) => {
    const buttons = row.actions.map((action) => {
      const slot = action.slot;
      const run = slot === undefined ? () => actions.dismantle(row.id) : () => actions.equip(row.id, slot);
      return actionButton(action.label, run, action.disabled);
    });
    return card(row.title, row.details, buttons, row.reason);
  };
  fillCards("sheet-equipment", gear.worn.map(gearCard), "身上沒有裝備");
  fillCards("sheet-stored", gear.stored.map(gearCard), "背包裡沒有裝備");
}

function renderRoleBar(c: Character): void {
  const bar = roleBar(c);
  byId("sheet-name").textContent = bar.title;
  byId("sheet-level").textContent = bar.level;
  byId("sheet-exp-text").textContent = bar.exp;
  const exp = byId<HTMLProgressElement>("sheet-exp");
  exp.max = bar.expMax;
  exp.value = bar.expValue;
  byId("sheet-coins").textContent = bar.coins;
  byId("sheet-badge").textContent = bar.badge;
  byId("sheet-badge").hidden = bar.badge === "";
}
