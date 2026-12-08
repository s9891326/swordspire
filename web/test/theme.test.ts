// 樣式變數與對比（UI-10）。
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

// style.css 只列出 @import，依序合併成與拆檔前相同的樣式表。
const index = readFileSync(new URL("../src/style.css", import.meta.url), "utf8");
const files = index.split("\n").filter((line) => line.startsWith("@import "));
const sheets = files.map((line) => readFileSync(new URL(`../src/${line.split('"')[1]}`, import.meta.url), "utf8"));
const css = sheets.join("\n").replace(/\/\*[\s\S]*?\*\//g, "");
const root = /:root\s*\{([^}]*)\}/.exec(css)?.[1] ?? "";
const rules = css.replace(root, "");

function color(name: string): string {
  const value = new RegExp(`--${name}:\\s*(#[0-9a-f]{6});`).exec(root)?.[1];
  assert.ok(value, `缺少色彩變數 --${name}`);
  return value;
}

/** WCAG 2.1 的相對亮度。 */
function luminance(hex: string): number {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: string, b: string): number {
  const [high = 0, low = 0] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (high + 0.05) / (low + 0.05);
}

test("文字與背景對比達 WCAG 2.1 AA（4.5:1）", () => {
  const texts = ["text", "muted", "accent", "ally", "enemy", "warning", "system"];
  const pairs = [...texts.flatMap((t) => [[t, "bg"], [t, "panel"]]), ["text", "warning-bg"], ["warning", "warning-bg"], ["bg", "accent"]];
  for (const [text = "", background = ""] of pairs) {
    const ratio = contrast(color(text), color(background));
    assert.ok(ratio >= 4.5, `--${text} 在 --${background} 上只有 ${ratio.toFixed(2)}:1`);
  }
});

test("控制項外框與焦點框對比達 3:1", () => {
  for (const edge of ["control-border", "focus"]) {
    for (const background of ["bg", "panel"]) {
      const ratio = contrast(color(edge), color(background));
      assert.ok(ratio >= 3, `--${edge} 在 --${background} 上只有 ${ratio.toFixed(2)}:1`);
    }
  }
});

test("色彩、字級、間距、圓角只在 :root 寫死數值", () => {
  const forbidden: [string, RegExp][] = [
    ["色彩", /#[0-9a-fA-F]{3,8}\b(?![-\w]*\s*[,{])|\b(?:rgba?|hsla?)\(/g],
    ["字級", /\bfont-size:(?!\s*var\()[^;]+/g],
    ["圓角", /\bborder-radius:(?!\s*var\()[^;]+/g],
    ["間距", /(?<![\w-])(?:padding|margin|gap|column-gap|row-gap|inset)(?:-[a-z-]+)?:[^;{}]*(?<![\w.-])\d*\.?\d+(?:px|rem|em)\b[^;]*/g],
  ];
  for (const [kind, pattern] of forbidden) assert.deepEqual(rules.match(pattern) ?? [], [], `${kind}應改用樣式變數`);
});
