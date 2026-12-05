// 提示訊息：成功訊息自動消失，失敗訊息保留到下一個操作或手動關閉。不碰 DOM，供單元測試。

export type NoticeKind = "success" | "error";

export interface Notice {
  /** 空字串表示不顯示。 */
  text: string;
  kind: NoticeKind;
  /** 附「重新連線」按鈕。 */
  canRetry: boolean;
}

/** 螢幕閱讀器要讀出的文字：成功訊息等目前的朗讀結束，失敗訊息立即打斷。 */
export function announcement({ text, kind }: Notice): { status: string; alert: string } {
  if (text === "") return { status: "", alert: "" };
  return kind === "success" ? { status: `成功：${text}`, alert: "" } : { status: "", alert: `注意：${text}` };
}

export interface Timers {
  set(run: () => void, ms: number): number;
  clear(id: number): void;
}

export const SUCCESS_MS = 4000;

const browserTimers: Timers = {
  set: (run, ms) => window.setTimeout(run, ms),
  clear: (id) => window.clearTimeout(id),
};

export type Notify = (text: string, kind?: NoticeKind, canRetry?: boolean) => void;

export function createNotifier(show: (notice: Notice) => void, timers: Timers = browserTimers): Notify {
  let pending: number | null = null;
  const notify: Notify = (text, kind = "error", canRetry = false) => {
    // 新訊息取消前一則的自動消失，避免把它提早收掉。
    if (pending !== null) timers.clear(pending);
    pending = null;
    show({ text, kind, canRetry });
    if (text !== "" && kind === "success") pending = timers.set(() => notify(""), SUCCESS_MS);
  };
  return notify;
}
