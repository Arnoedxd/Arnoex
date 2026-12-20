const fs = require("node:fs");
const path = require("node:path");
const { webpack } = require("next/dist/compiled/webpack/webpack");

process.chdir(path.resolve(__dirname, ".."));
const dir = path.resolve("../studio-preview/cyb-card");
fs.mkdirSync(dir, { recursive: true });
fs.writeFileSync(
  path.join(dir, "api.js"),
  `export const api = { cybOverview: async () => ({
    counts: { facts: 4, hints: 2, findings: 3, assets: 7 },
    last_synced_at: "2026-12-16T00:00:00Z",
    recent: [
      { id: 11, task_id: 7, task_name: "演示任务", kind: "finding", state: "confirmed", title: "CYB 同步发现示例", summary: "由 CYB 桥接同步到 ARNOEX 的只读记录。", updated_at: "2026-12-16T00:00:00Z" },
      { id: 12, task_id: 7, kind: "hint", state: "active", title: "CYB 正在验证的方向", updated_at: "2026-12-15T23:30:00Z" }
    ]
  }) };`,
);
fs.writeFileSync(
  path.join(dir, "entry.js"),
  `import React from "react";
import { createRoot } from "react-dom/client";
import { CybOverviewCard } from "@/app/(main)/system/settings/_components/cyb-overview-card";
createRoot(document.querySelector("main")).render(React.createElement(CybOverviewCard));
setTimeout(() => {
  const card = document.querySelector('[data-slot="card"]');
  const text = card?.innerText || "";
  document.title = JSON.stringify({
    title: text.includes("CYB 联动概览"),
    facts: text.includes("事实"),
    rows: card?.querySelectorAll("li").length || 0,
    overflow: document.documentElement.scrollWidth > innerWidth,
    alert: document.querySelector('[role="alert"]')?.innerText || "",
  });
}, 900);`,
);

const from = path.resolve("src/app/globals.css");
require("postcss")([require("@tailwindcss/postcss")({ base: path.resolve("src") })])
  .process(fs.readFileSync(from, "utf8"), { from })
  .then(({ css }) => {
    for (const [width, theme] of [
      [390, "dark"],
      [1440, "light"],
    ]) {
      const doc = `<!doctype html><html lang="zh-CN" class="${theme}"><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline';script-src 'self' file:"><style>${css}main{padding:16px;max-width:36rem}</style><body><main></main><script src="bundle.js"></script></body></html>`;
      fs.writeFileSync(
        path.join(dir, `${width}.html`),
        `<!doctype html><meta charset="utf-8"><style>body{margin:0}iframe{border:0;display:block}</style><iframe width=${width} height=${width === 390 ? 720 : 900} srcdoc="${doc.replaceAll("&", "&amp;").replaceAll('"', "&quot;")}"></iframe><script>setTimeout(()=>document.title=document.querySelector("iframe").contentDocument.title,1300)</script>`,
      );
    }
  });

webpack(
  {
    mode: "production",
    entry: path.join(dir, "entry.js"),
    output: { path: dir, filename: "bundle.js" },
    optimization: { minimize: false },
    resolve: {
      extensions: [".tsx", ".ts", ".js", ".mjs"],
      modules: [path.resolve("node_modules"), "node_modules"],
      alias: { "@/lib/api$": path.join(dir, "api.js"), "@": path.resolve("src") },
    },
    module: {
      rules: [{ test: /\.tsx?$/, loader: path.resolve("scripts/ui-ts-loader.cjs") }],
    },
  },
  (err, stats) => {
    if (err || stats.hasErrors()) {
      console.error(err || stats.toString({ all: false, errors: true }));
      process.exitCode = 1;
    }
  },
);
