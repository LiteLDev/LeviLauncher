import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {test} from "node:test";
import ts from "typescript";

const src = readFileSync(new URL("../src/utils/updateSummary.ts", import.meta.url), "utf8");
const exports = {};
new Function("exports", ts.transpileModule(src, {
  compilerOptions: {module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022},
}).outputText)(exports);
const {updateSummary} = exports;

test("hover shows two changes without duplicating release headings or links", () => {
  assert.deepEqual(updateSummary("# v1.2.0\r\n## 更新内容\n- **修复下载**\n* [更新模组](https://example.com)\n第三行"), ["修复下载","更新模组"]);
});
test("skip fenced examples, images and links without descriptions", () => {
  assert.deepEqual(updateSummary("~~~sh\ninstall\n~~~\n![badge](url)\nhttps://example.com\n1. 支持断点续传"), ["支持断点续传"]);
  assert.deepEqual(updateSummary("## What's changed\n\n---"), []);
});
