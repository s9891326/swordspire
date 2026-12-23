// 靜態版的組隊區塊：連線提示、隊長的提醒與手動連線碼（WEB-06）。
import { app, notify, send } from "../app.ts";
import { byId, make } from "../dom.ts";
import { answerOffer, createOffer, ManualError, type Offer } from "./manual.ts";
import type { Network } from "./network.ts";

function button(label: string, run: () => Promise<void> | void): HTMLButtonElement {
  const b = make("button", "", label) as HTMLButtonElement;
  b.type = "button";
  b.addEventListener("click", async () => {
    b.disabled = true;
    try {
      await run();
    } catch (error) {
      notify(error instanceof ManualError ? error.message : "無法建立連線，請再試一次。");
    }
    b.disabled = false;
  });
  return b;
}

/** 可貼上或複製連線碼的欄位。 */
function codeField(label: string, readOnly: boolean): { row: HTMLElement; area: HTMLTextAreaElement } {
  const row = make("label", "manual-code", label);
  const area = document.createElement("textarea");
  area.rows = 3;
  area.readOnly = readOnly;
  area.spellcheck = false;
  area.addEventListener("focus", () => area.select());
  row.append(area);
  return { row, area };
}

function copyButton(area: HTMLTextAreaElement): HTMLButtonElement {
  return button("複製", async () => {
    try {
      await navigator.clipboard.writeText(area.value);
      notify("已複製。", "success");
    } catch {
      area.select();
      notify("無法自動複製，請自行選取文字複製。");
    }
  });
}

function steps(title: string, ...children: HTMLElement[]): HTMLDetailsElement {
  const details = make("details", "manual") as HTMLDetailsElement;
  details.append(make("summary", "", title), ...children);
  return details;
}

function guestPanel(network: Network): HTMLElement {
  const offer = codeField("1. 貼上隊長給你的連線碼", false);
  const answer = codeField("2. 把這段回覆碼傳給隊長，等對方貼上", true);
  const second = make("div", "");
  second.hidden = true;
  second.append(answer.row, copyButton(answer.area));
  const create = button("產生回覆碼", async () => {
    const reply = await answerOffer(offer.area.value);
    answer.area.value = reply.text;
    second.hidden = false;
    reply.link.then(
      (link) => {
        second.hidden = true;
        offer.area.value = "";
        network.prepare(reply.code, link);
        send("party.join", { code: reply.code });
      },
      (error: Error) => notify(error.message),
    );
  });
  return steps("連不上？改用手動連線碼", offer.row, create, second);
}

function hostPanel(network: Network): HTMLElement {
  const offer = codeField("1. 把這段連線碼傳給一位隊員", true);
  const answer = codeField("2. 貼上對方傳回的回覆碼", false);
  const rest = make("div", "");
  rest.hidden = true;
  let current: Offer | null = null;
  const create = button("產生連線碼", async () => {
    if (!app.party) return;
    current?.cancel();
    current = await createOffer(app.party.code);
    offer.area.value = current.text;
    answer.area.value = "";
    rest.hidden = false;
  });
  const connect = button("連線", async () => {
    if (!current) return;
    const link = await current.accept(answer.area.value);
    current = null; // 每組連線碼只能給一個人
    rest.hidden = true;
    network.accept(link);
  });
  rest.append(offer.row, copyButton(offer.area), answer.row, connect);
  const panel = make("div", "host-only");
  panel.append(
    make("p", "hint", "你的瀏覽器是這支隊伍的主機，請保持網頁開啟。手機切到其他 App 可能讓全隊暫停，建議用電腦當隊長。"),
    steps("隊員連不上？產生手動連線碼（每人一組）", create, rest),
  );
  return panel;
}

/** 顯示或收起尋找隊長的說明；沒有連上時由核心回報原因。 */
export function showSearching(active: boolean): void {
  byId("party-searching").textContent = active ? "正在連線到隊長，最多 30 秒…" : "";
  // 爬塔中看不到組隊區塊，改用通知；戰鬥在隊長那邊照常進行。
  if (app.battle === null || app.battle.ended) return;
  if (active) notify("和隊長的連線中斷，正在重新連線，戰鬥照常進行…");
}

/** 需在綁定頁面操作之前呼叫。 */
export function bindPartyPanel(network: Network): void {
  const status = make("p", "hint");
  status.id = "party-searching";
  status.setAttribute("role", "status");
  byId("party-join").after(status);
  byId("party-none").append(guestPanel(network));
  byId("party-own").append(hostPanel(network));
}
