import assert from "node:assert/strict";
import { test } from "node:test";
import { numbered, ordered } from "../src/static/ordered.ts";

test("先到的小訊息等前面的大訊息送達才交付", () => {
  const number = numbered();
  const [a, b, c] = [number("快照:大"), number("整備點"), number("")] as const;
  const got: string[] = [];
  const receive = ordered((text) => got.push(text));
  receive(b);
  receive(c);
  assert.deepEqual(got, []);
  receive(a);
  assert.deepEqual(got, ["快照:大", "整備點", ""]);
});

test("重複或格式不符的訊息不交付", () => {
  const got: string[] = [];
  const receive = ordered((text) => got.push(text));
  for (const message of ["1:a", "1:a", "0:x", "x", ":x", "1.5:x", "2:b"]) receive(message);
  assert.deepEqual(got, ["a", "b"]);
});
