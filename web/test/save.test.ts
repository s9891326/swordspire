import assert from "node:assert/strict";
import { test } from "node:test";
import { fileName, summarize } from "../src/static/save.ts";

test("從存檔讀出角色摘要，其他檔案回傳 null", () => {
  assert.deepEqual(summarize('{"version":1,"character":{"Name":"測試者","Level":3}}'), { name: "測試者", level: 3 });
  for (const text of ["", "[]", "null", "{}", '{"version":1}', '{"version":1,"character":{"Name":1,"Level":3}}']) {
    assert.equal(summarize(text), null, text);
  }
});

test("匯出的檔名含角色與日期", () => {
  assert.equal(fileName("測試者", new Date(2026, 0, 5)), "劍塔紀元-測試者-20260105.json");
  assert.equal(fileName("", new Date(2026, 11, 25)), "劍塔紀元-存檔-20261225.json");
});
