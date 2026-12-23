// 招式說明（CHR-09、UI-15）：角色頁的招式明細，以及點戰報招式名稱開出的說明卡。
import { byId, make } from "./dom.ts";
import type { MoveInfo } from "./protocol.ts";
import { placeTip } from "./tooltip.ts";
import { request } from "./transport.ts";

/** 招式的描述與各項數值：每行「標籤：內容」拆成兩欄；沒有標籤的行（如註記）橫跨兩欄。 */
export function moveDetail(move: MoveInfo): HTMLElement {
  const detail = make("div", "move-detail");
  const list = make("dl", "");
  for (const line of move.lines) {
    const at = line.indexOf("：");
    if (at < 0) {
      list.append(make("dd", "move-note", line));
      continue;
    }
    list.append(make("dt", "", line.slice(0, at)), make("dd", "", line.slice(at + 1)));
  }
  detail.append(make("p", "", move.description), list);
  return detail;
}

/** 戰報裡的招式名稱。 */
export function moveButton(id: string, name: string): HTMLButtonElement {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "move-name";
  button.dataset.move = id;
  button.setAttribute("aria-haspopup", "dialog");
  button.textContent = name;
  return button;
}

let catalog: Promise<Map<string, MoveInfo>> | null = null;

/** 招式資料整份讀一次；讀取失敗時下次點選再試。 */
function moves(): Promise<Map<string, MoveInfo>> {
  catalog ??= request("/api/moves")
    .then(async (response) => {
      if (!response.ok) throw new Error("無法讀取招式說明");
      const body = (await response.json()) as { moves: MoveInfo[] };
      return new Map(body.moves.map((move) => [move.id, move]));
    })
    .catch((error: unknown) => {
      catalog = null;
      throw error;
    });
  return catalog;
}

/** 開出說明卡的招式名稱；null 代表卡片沒有開。 */
let opener: HTMLElement | null = null;

export function closeMoveCard(): void {
  byId("move-card").hidden = true;
  opener = null;
}

/** 收合並把焦點放回招式名稱；不因此捲動戰報。 */
function dismiss(): void {
  const back = opener;
  closeMoveCard();
  if (back?.isConnected) back.focus({ preventScroll: true });
}

async function open(button: HTMLElement): Promise<void> {
  opener = button;
  // 先記住位置：讀取資料期間戰報可能捲動或重畫。
  const anchor = button.getBoundingClientRect();
  let move: MoveInfo | undefined;
  try {
    move = (await moves()).get(button.dataset.move ?? "");
  } catch {
    move = undefined;
  }
  // 讀取期間已收合，或又點了別的招式。
  if (opener !== button) return;
  const card = byId("move-card");
  byId("move-card-title").textContent = move?.name ?? button.textContent;
  byId("move-card-body").replaceChildren(move ? moveDetail(move) : make("p", "", "無法讀取招式說明，請再試一次。"));
  card.hidden = false;
  const view = document.documentElement;
  const at = placeTip(
    anchor,
    { width: card.offsetWidth, height: card.offsetHeight },
    { width: view.clientWidth, height: view.clientHeight },
  );
  card.style.left = `${at.left}px`;
  card.style.top = `${at.top}px`;
  byId("move-card-close").focus({ preventScroll: true });
}

/** 點招式名稱（含鍵盤按下）開卡片；按 Escape、點卡片外或關閉鈕收合。只需呼叫一次。 */
export function bindMoveCard(): void {
  document.addEventListener("click", (event) => {
    const target = event.target as Element;
    const button = target.closest<HTMLElement>(".move-name");
    if (button) void open(button);
    else if (opener && !target.closest("#move-card")) closeMoveCard();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key !== "Escape" || !opener) return;
    event.preventDefault();
    dismiss();
  });
  byId("move-card-close").addEventListener("click", (event) => {
    event.stopPropagation();
    dismiss();
  });
}
