// 參戰者卡片。卡片只建立一次，之後更新內容，血條的過場動畫才不會中斷。
import { byId, make } from "./dom.ts";
import type { Fighter } from "./protocol.ts";
import { modeName, partText, percent, PLAYER_TEAM, statusText } from "./state.ts";


interface Card {
  root: HTMLElement;
  name: HTMLElement;
  mode: HTMLElement;
  status: HTMLElement;
  parts: HTMLElement;
  hp: Bar;
  sp: Bar;
}

interface Bar {
  root: HTMLElement;
  fill: HTMLElement;
  value: HTMLElement;
}

const cards = new Map<string, Card>();

function makeBar(kind: string, label: string): Bar {
  const root = make("div", `bar ${kind}`);
  const track = make("div", "track");
  const fill = make("div", "fill");
  const value = make("span", "value");
  track.append(fill);
  root.append(make("span", "label", label), track, value);
  return { root, fill, value };
}

function makeCard(): Card {
  const root = make("article", "fighter");
  const head = make("div", "head");
  const name = make("strong", "name");
  const mode = make("span", "mode");
  const status = make("span", "status");
  head.append(name, status, mode);
  const parts = make("ul", "parts");
  const hp = makeBar("hp", "HP");
  const sp = makeBar("sp", "SP");
  root.append(head, hp.root, sp.root, parts);
  return { root, name, mode, status, parts, hp, sp };
}

function setBar(bar: Bar, value: number, max: number): void {
  bar.root.hidden = max <= 0;
  bar.fill.style.width = `${percent(value, max)}%`;
  bar.value.textContent = `${value}/${max}`;
}

export function clearFighters(): void {
  cards.clear();
  byId("allies").replaceChildren();
  byId("enemies").replaceChildren();
}

/** you 是自己角色的 ID。 */
export function renderFighters(fighters: Fighter[], you: string): void {
  for (const f of fighters) {
    let card = cards.get(f.id);
    if (!card) {
      card = makeCard();
      cards.set(f.id, card);
      byId(f.team === PLAYER_TEAM ? "allies" : "enemies").append(card.root);
    }
    card.name.textContent = f.name;
    card.mode.textContent = f.mode ? modeName(f.mode) : "";
    card.mode.hidden = !f.mode;
    card.status.textContent = statusText(f);
    card.parts.hidden = !f.parts?.length;
    card.parts.replaceChildren(
      ...(f.parts ?? []).map((p) => make("li", p.broken ? "part broken" : "part", partText(p))),
    );
    card.root.dataset.phase = f.phase;
    card.root.toggleAttribute("data-self", f.id === you);
    if (f.id === you) card.root.setAttribute("aria-current", "true");
    setBar(card.hp, f.hp, f.max_hp);
    setBar(card.sp, f.sp, f.max_sp);
  }
}
