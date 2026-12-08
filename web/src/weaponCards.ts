// 建立角色畫面的起始武器卡片（UI-19）。資料由伺服器依 content/ 提供，這裡只決定用詞與排版。
import { make } from "./dom.ts";
import type { WeaponOption } from "./protocol.ts";

const speedText: Record<WeaponOption["speed"], string> = { fast: "快", medium: "中", slow: "慢" };
const defenseText: Record<WeaponOption["defense"], string> = { parry: "招架", dodge: "迴避", block: "格擋" };

/** 卡片上定位說明以下的三行資訊。 */
export function weaponFacts(w: WeaponOption): string[] {
  return [`普攻速度：${speedText[w.speed]}`, `防禦傾向：${defenseText[w.defense]}`, `第一招：${w.first_skill}`];
}

/** 以單選鈕呈現的武器卡片：方向鍵切換、預設選第一把；重畫時保留原本的選擇。 */
export function renderWeaponCards(list: HTMLElement, weapons: WeaponOption[]): void {
  const previous = selectedWeapon(list);
  const keep = weapons.some((w) => w.id === previous);
  list.replaceChildren(
    ...weapons.map((w, i) => {
      const card = make("label", "weapon-card");
      const input = document.createElement("input");
      input.type = "radio";
      input.name = "weapon";
      input.value = w.id;
      input.checked = keep ? w.id === previous : i === 0;
      const facts = make("ul", "weapon-facts");
      facts.append(...weaponFacts(w).map((line) => make("li", "", line)));
      card.append(input, make("strong", "weapon-name", w.name), make("span", "weapon-desc", w.description), facts);
      return card;
    }),
  );
}

export function selectedWeapon(list: HTMLElement): string {
  return list.querySelector<HTMLInputElement>("input[name=weapon]:checked")?.value ?? "";
}
