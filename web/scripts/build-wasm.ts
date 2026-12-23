// 把遊戲核心編譯成 WASM，放進靜態版的公開檔案目錄（web/static/）。
import { execFileSync } from "node:child_process";
import { copyFileSync, mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { constants, gzipSync } from "node:zlib";

/** 壓縮後的大小上限（WEB-01）。 */
const LIMIT = 5 * 1024 * 1024;

const root = resolve(import.meta.dirname, "../..");
const out = join(root, "web/static");
const wasm = join(out, "game.wasm");

mkdirSync(out, { recursive: true });
// 名稱以 VITE_ 開頭，前端建置時也讀得到，兩邊的版本才會相同。
const version = process.env.VITE_VERSION ?? "dev";
execFileSync("go", ["build", "-trimpath", `-ldflags=-s -w -X main.version=${version}`, "-o", wasm, "./cmd/wasm"], {
  cwd: root,
  env: { ...process.env, GOOS: "js", GOARCH: "wasm" },
  stdio: "inherit",
});
// 自行壓縮，不依賴網站主機是否壓縮 WASM。副檔名避開 .gz，以免主機自動加上 Content-Encoding。
const packed = gzipSync(readFileSync(wasm), { level: constants.Z_BEST_COMPRESSION });
rmSync(wasm);
writeFileSync(join(out, "game.bin"), packed);
const goroot = execFileSync("go", ["env", "GOROOT"], { encoding: "utf8" }).trim();
copyFileSync(join(goroot, "lib/wasm/wasm_exec.js"), join(out, "wasm_exec.js"));

console.log(`game.bin ${(packed.length / 1024 / 1024).toFixed(2)} MB`);
if (packed.length > LIMIT) {
  console.error(`超過上限 ${LIMIT / 1024 / 1024} MB`);
  process.exit(1);
}
