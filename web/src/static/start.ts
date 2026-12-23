// 靜態版的啟動流程：調整頁面、啟動核心，並在爬塔中離開頁面前提醒。
import { app, notify } from "../app.ts";
import { byId } from "../dom.ts";
import { useTransport } from "../transport.ts";
import { Core, startCore } from "./core.ts";
import { adaptPage } from "./page.ts";
import { bindSave } from "./save.ts";

export function startStatic(): void {
  adaptPage();
  const core = new Core(startCore());
  useTransport(core);
  // 啟動失敗的原因由連線流程顯示。
  core.ready.then((version) => (byId("version").textContent = `版本 ${version}`), () => {});
  bindSave(core, notify, () => {
    leaving = true;
    location.reload();
  });
  let leaving = false;
  window.addEventListener("beforeunload", (event) => {
    // 進行中的爬塔只存在這個分頁裡。
    if (!leaving && app.battle && !app.battle.ended) event.preventDefault();
  });
  // 請瀏覽器在空間不足時保留存檔；被拒絕時照常遊玩。
  void navigator.storage?.persist?.();
}
