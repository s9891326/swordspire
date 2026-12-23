// 連線測試頁：確認這台裝置能執行遊戲核心，並能與另一台裝置直接連線（WEB-01）。
import { byId } from "../dom.ts";
import { startCore } from "./core.ts";
import { type Link, relays, rendezvous, type Rendezvous } from "./link.ts";

const ALPHABET = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ";

type CoreMessage =
  | { type: "ready"; load_ms: number }
  | { type: "trial"; battle_ms: number; lines: string[] }
  | { type: "failed"; message: string };

const coreStatus = byId("core-status");
const trialButton = byId<HTMLButtonElement>("trial");
const opened = performance.now();
const core = startCore();

core.addEventListener("message", (event: MessageEvent<CoreMessage>) => {
  const message = event.data;
  if (message.type === "ready") {
    const total = Math.round(performance.now() - opened);
    coreStatus.textContent = `已載入：共 ${total} 毫秒（其中讀取遊戲內容 ${Math.round(message.load_ms)} 毫秒）`;
    trialButton.disabled = false;
  } else if (message.type === "trial") {
    coreStatus.textContent = `戰鬥完成：${message.battle_ms.toFixed(1)} 毫秒，${message.lines.length} 行戰報`;
    byId("trial-report").textContent = message.lines.join("\n");
  } else {
    coreStatus.textContent = `無法執行：${message.message}`;
  }
});
trialButton.addEventListener("click", () => core.postMessage({ type: "trial" }));

const linkStatus = byId("link-status");
const codeInput = byId<HTMLInputElement>("code");
let current: Rendezvous | null = null;
let started = 0;

function report(text: string): void {
  const line = document.createElement("li");
  line.textContent = `${((performance.now() - started) / 1000).toFixed(1)} 秒：${text}`;
  linkStatus.append(line);
}

function accept(link: Link): void {
  report("已連上對方，測試傳輸中");
  // 超過單一封包的大小，確認長訊息會完整送達。
  const payload = "劍".repeat(40_000);
  const sent = performance.now();
  link.onmessage = (text) => {
    if (text.startsWith("ping:")) link.send(`pong:${text.slice(5)}`);
    else if (text === `pong:${payload}`) report(`傳輸正常，來回 ${Math.round(performance.now() - sent)} 毫秒`);
    else report("收到的內容不正確");
  };
  link.onclose = () => report("對方已中斷");
  link.send(`ping:${payload}`);
}

function connect(code: string): void {
  current?.leave();
  linkStatus.replaceChildren();
  started = performance.now();
  codeInput.value = code;
  report(`等待對方輸入 ${code}`);
  current = rendezvous(code, { link: accept, failed: () => report("找到對方，但無法直接連線") });
  setTimeout(() => report(`配對中繼站 ${relays().open}／${relays().total} 可用`), 5000);
}

byId("create").addEventListener("click", () => {
  const bytes = crypto.getRandomValues(new Uint8Array(6));
  connect([...bytes].map((b) => ALPHABET[b % ALPHABET.length]).join(""));
});
byId<HTMLFormElement>("join").addEventListener("submit", (event) => {
  event.preventDefault();
  const code = codeInput.value.trim().toUpperCase();
  if (code) connect(code);
});
