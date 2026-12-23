// 組隊畫面。操作只送出意圖，畫面依伺服器回傳的狀態重畫。
import { byId, make } from "./dom.ts";
import { STATIC } from "./edition.ts";
import { canDepart, isLeader, memberText, self, summaryText, titleText } from "./party.ts";
import type { Party, PartySummary } from "./protocol.ts";
import { allStartStages, stageName } from "./tower.ts";

type Send = (type: string, data: object) => void;

function button(label: string, onClick: () => void): HTMLButtonElement {
  const b = make("button", "", label) as HTMLButtonElement;
  b.type = "button";
  b.addEventListener("click", onClick);
  return b;
}

function row(text: string, ...actions: HTMLButtonElement[]): HTMLElement {
  const item = make("li", "");
  item.append(make("span", "", text), ...actions);
  return item;
}

/** 公開隊伍的一列：名稱與條件在上，簡介在下，加入鈕在右。 */
function listing(s: PartySummary, join: HTMLButtonElement): HTMLElement {
  const item = make("li", "party-listing");
  const text = make("div", "");
  text.append(make("strong", "", s.name), make("span", "", summaryText(s)));
  if (s.description) text.append(make("p", "party-about", s.description));
  item.append(text, join);
  return item;
}

/** 填入公開隊伍的起始關篩選選項，塔的結構取得後呼叫一次。 */
export function renderStartFilter(): void {
  const options = allStartStages().map((n) => new Option(stageName(n), String(n)));
  byId<HTMLSelectElement>("party-filter").replaceChildren(new Option("全部", "0"), ...options);
}

/** 綁定組隊畫面的固定操作，只需呼叫一次。 */
export function bindParty(send: Send): void {
  byId<HTMLFormElement>("party-create").addEventListener("submit", (event) => {
    event.preventDefault();
    send("party.create", {
      public: byId<HTMLInputElement>("party-public").checked,
      name: byId<HTMLInputElement>("party-name").value.trim(),
      description: byId<HTMLInputElement>("party-description").value.trim(),
    });
  });
  byId<HTMLFormElement>("party-join").addEventListener("submit", (event) => {
    event.preventDefault();
    send("party.join", { code: byId<HTMLInputElement>("party-code").value.trim() });
  });
  byId<HTMLFormElement>("party-search").addEventListener("submit", (event) => {
    event.preventDefault();
    // 「全部」是 0，代表不篩選。
    send("party.list", { floor: Number(byId<HTMLSelectElement>("party-filter").value) });
  });
  byId<HTMLSelectElement>("party-mode").addEventListener("change", (event) => {
    send("party.mode", { mode: (event.target as HTMLSelectElement).value });
  });
  byId("party-depart").addEventListener("click", () => send("party.depart", {}));
  byId("party-leave").addEventListener("click", () => send("party.leave", {}));
  byId<HTMLSelectElement>("party-floor").addEventListener("change", (event) => {
    send("party.floor", { floor: Number((event.target as HTMLSelectElement).value) });
  });
}

/** 上次畫面上是否在隊伍中；只有進出隊伍時才改變組隊區塊的展開狀態。 */
let shownInParty: boolean | null = null;

export function renderParty(party: Party | null, connected: boolean, send: Send): void {
  byId("party-none").hidden = party !== null;
  byId("party-own").hidden = party === null;
  byId("party-summary").textContent = party ? party.name : STATIC ? "建立隊伍，或用邀請碼加入朋友" : "建立、加入或查看公開隊伍";
  if (shownInParty !== (party !== null)) {
    shownInParty = party !== null;
    byId<HTMLDetailsElement>("party").open = shownInParty;
  }
  if (party) {
    const leader = isLeader(party);
    byId("party").dataset.leader = String(leader);
    byId("party-heading").textContent = party.name;
    byId("party-about").textContent = party.description;
    byId("party-about").hidden = party.description === "";
    byId("party-title").textContent = titleText(party);
    byId("party-members").replaceChildren(
      ...party.members.map((m) => {
        if (!leader || m.id === party.you) return row(memberText(m));
        const actions = [button("轉移隊長", () => send("party.transfer", { member_id: m.id }))];
        if (!party.in_battle) actions.push(button("移出", () => send("party.kick", { member_id: m.id })));
        return row(memberText(m), ...actions);
      }),
    );
    const floor = byId<HTMLSelectElement>("party-floor");
    floor.replaceChildren(...party.floors.map((f) => new Option(stageName(f), String(f))));
    floor.value = String(party.floor);
    byId<HTMLSelectElement>("party-mode").value = self(party)?.mode ?? "attack";
    byId("party-depart").hidden = !leader;
  }
  const controls = byId("party").querySelectorAll<HTMLButtonElement>("button, select, input");
  for (const control of controls) control.disabled = !connected;
  if (party) {
    const inTown = connected && !party.in_battle;
    byId<HTMLSelectElement>("party-floor").disabled = !inTown || !isLeader(party);
    byId<HTMLSelectElement>("party-mode").disabled = !inTown;
    byId<HTMLButtonElement>("party-depart").disabled = !connected || !canDepart(party);
  }
}

export function renderPartyList(parties: PartySummary[], send: Send): void {
  const items = parties.map((s) =>
    listing(s, button("加入", () => send("party.join", { code: s.code }))),
  );
  byId("party-list").replaceChildren(...(items.length > 0 ? items : [make("li", "", "沒有符合的公開隊伍。")]));
}
