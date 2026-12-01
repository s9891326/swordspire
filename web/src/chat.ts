// 隊伍聊天畫面。內容由伺服器驗證後轉發，一律當作純文字顯示。
import { byId, make } from "./dom.ts";
import type { Chat, ChatMessage } from "./protocol.ts";

/** 畫面保留的訊息數。 */
const KEEP = 100;
/** 距離底端在此範圍內視為停在底端（像素）。 */
const BOTTOM_SLACK = 8;

type Send = (type: string, data: object) => void;

export function chatText(m: ChatMessage): string {
  return `${m.name}：${m.text}`;
}

/** 綁定送出表單，只需呼叫一次。 */
export function bindChat(send: Send): void {
  byId<HTMLFormElement>("chat-form").addEventListener("submit", (event) => {
    event.preventDefault();
    const input = byId<HTMLInputElement>("chat-text");
    if (input.value.trim() === "") return;
    send("chat.send", { text: input.value });
    input.value = "";
  });
}

/** 只在隊伍中顯示聊天。 */
export function showChat(inParty: boolean, connected: boolean): void {
  byId("chat").hidden = !inParty;
  byId<HTMLInputElement>("chat-text").disabled = !connected;
  byId<HTMLButtonElement>("chat-send").disabled = !connected;
}

/** 顯示新訊息；往回捲看時不跟著捲動。 */
export function receiveChat(chat: Chat): void {
  const log = byId("chat-log");
  const follow = chat.history || log.scrollHeight - log.scrollTop - log.clientHeight <= BOTTOM_SLACK;
  const rows = chat.messages.map((m) => make("p", "", chatText(m)));
  if (chat.history) log.replaceChildren(...rows);
  else log.append(...rows);
  while (log.children.length > KEEP) log.firstElementChild?.remove();
  if (follow) log.scrollTop = log.scrollHeight;
}

export function clearChat(): void {
  byId("chat-log").replaceChildren();
  byId<HTMLInputElement>("chat-text").value = "";
}
