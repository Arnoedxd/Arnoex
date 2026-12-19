import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";
import ts from "typescript";

// Run the real restore callback without mounting the popover or opening a browser.
const source = readFileSync(new URL("../src/app/(main)/_components/sidebar/layout-controls.tsx", import.meta.url), "utf8");
const start = source.indexOf("const handleRestore");
const end = source.indexOf("return (", start);
assert.ok(start > 0 && end > start);
const js = ts.transpileModule(source.slice(start, end), { compilerOptions: { target: ts.ScriptTarget.ES2022 } }).outputText;
const keys = ["theme_preset", "theme_mode", "content_layout", "navbar_style", "sidebar_variant", "sidebar_collapsible", "font", "ui_scale"];
const writes = [];
const updates = [];
const ctx = {
  PREFERENCE_DEFAULTS: Object.fromEntries(keys.map((key) => [key, "default"])),
  persistPreference: (key, value) => writes.push([key, value]),
  applyThemePreset: () => {},
  applyThemeMode: () => "light",
  applyContentLayout: () => {},
  applyNavbarStyle: () => {},
  applySidebarVariant: () => {},
  applySidebarCollapsible: () => {},
  applyFont: () => {},
  applyUIScale: () => {},
  setThemePreset: (v) => updates.push(["theme_preset", v]),
  setThemeMode: (v) => updates.push(["theme_mode", v]),
  setResolvedThemeMode: () => {},
  setContentLayout: (v) => updates.push(["content_layout", v]),
  setNavbarStyle: (v) => updates.push(["navbar_style", v]),
  setSidebarVariant: (v) => updates.push(["sidebar_variant", v]),
  setSidebarCollapsible: (v) => updates.push(["sidebar_collapsible", v]),
  setFont: (v) => updates.push(["font", v]),
  setUIScale: (v) => updates.push(["ui_scale", v]),
};
runInNewContext(`${js}\nhandleRestore();`, ctx);
const expected = keys.map((key) => [key, "default"]);
assert.deepEqual(writes, expected);
assert.deepEqual(updates, expected);
console.log(`PASS: restore rewrote all ${keys.length} preference defaults`);
