// 存檔的匯出與匯入（WEB-03）。
import { byId } from "../dom.ts";
import type { Notify } from "../notice.ts";
import type { Core } from "./core.ts";

export interface SaveSummary {
  name: string;
  level: number;
}

/** 從匯出的檔案讀出角色摘要，供覆蓋前確認；不是存檔時回傳 null。完整檢查由核心負責。 */
export function summarize(text: string): SaveSummary | null {
  try {
    const { version, character } = JSON.parse(text) as { version?: unknown; character?: { Name?: unknown; Level?: unknown } };
    if (typeof version !== "number" || typeof character?.Name !== "string" || typeof character.Level !== "number") return null;
    return { name: character.Name, level: character.Level };
  } catch {
    return null;
  }
}

export function fileName(name: string, now: Date): string {
  const day = [now.getFullYear(), now.getMonth() + 1, now.getDate()].map((n) => String(n).padStart(2, "0")).join("");
  return `劍塔紀元-${name || "存檔"}-${day}.json`;
}

/** 綁定設定選單裡的存檔操作。 */
export function bindSave(core: Core, notify: Notify, onReplaced: () => void): void {
  const picker = byId<HTMLInputElement>("save-file");
  const confirm = byId("save-confirm");
  let chosen = "";
  const reset = (): void => {
    chosen = "";
    picker.value = "";
    confirm.hidden = true;
  };

  byId("save-export").addEventListener("click", async () => {
    const text = await core.exportSave();
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([text], { type: "application/json" }));
    link.download = fileName(summarize(text)?.name ?? "", new Date());
    link.click();
    // 下載開始後才能釋放。
    setTimeout(() => URL.revokeObjectURL(link.href), 60_000);
    notify("已匯出存檔。檔案等同你的身分，請不要交給別人。", "success");
  });
  byId("save-import").addEventListener("click", () => picker.click());
  picker.addEventListener("change", async () => {
    const file = picker.files?.[0];
    if (!file) return;
    const text = await file.text();
    const summary = summarize(text);
    if (!summary) {
      reset();
      notify("這不是劍塔紀元的存檔。");
      return;
    }
    chosen = text;
    byId("save-confirm-text").textContent = `匯入「${summary.name}」（等級 ${summary.level}）會覆蓋目前的存檔，無法復原。`;
    confirm.hidden = false;
    byId("save-confirm-yes").focus();
  });
  byId("save-confirm-no").addEventListener("click", reset);
  byId("save-confirm-yes").addEventListener("click", async () => {
    const error = await core.importSave(chosen);
    reset();
    if (error) notify(`匯入失敗：${error}`);
    else onReplaced();
  });
}
