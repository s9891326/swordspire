// 目前建置的是伺服器版還是靜態版（docs/requirements/08-static-web.md）。

/** 靜態版：不需要伺服器，遊戲核心在瀏覽器執行。建置時決定，另一版的程式不會打包。 */
export const STATIC: boolean = import.meta.env?.MODE === "static";

/** 請求沒有得到回應時的說明。 */
export const unreachable = STATIC ? "遊戲沒有回應，請重新整理網頁" : "無法連到伺服器";
