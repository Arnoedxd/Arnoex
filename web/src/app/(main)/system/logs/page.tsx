import * as React from "react";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { sseUrl } from "@/lib/api";
import { MOCK } from "@/lib/mock/enabled";
import type { LogLine } from "@/lib/types";
import { cn } from "@/lib/utils";
import { appendLive } from "./live-buffer";

// Mock demo：无后端 SSE，塞几行示例日志。
const MOCK_LOGS: LogLine[] = [
  { seq: 1, ts: "2026-07-26T03:55:00Z", level: "info", tag: "engine", text: "Arnoex v0.1.0 backend listening on :8787 (workers=3)" },
  { seq: 2, ts: "2026-07-26T03:55:01Z", level: "info", tag: "config", text: "LLM configured from DB: anthropic / claude-opus-4-8" },
  { seq: 3, ts: "2026-07-26T03:56:10Z", level: "info", tag: "planner", text: "task t-acme-web: 第 3 轮规划，生成意图 i-4" },
  { seq: 4, ts: "2026-07-26T03:57:00Z", level: "warn", tag: "guard", text: "block bash: 目标越界 out.evil.example 不在 scope 内" },
  { seq: 5, ts: "2026-07-26T03:57:30Z", level: "info", tag: "work#1", text: "report_finding: Default Credentials (high) 已落库" },
  { seq: 6, ts: "2026-07-26T03:58:20Z", level: "error", tag: "work#3", text: "intercept: mysqldump 命中破坏性规则，等待人工审批" },
];

const levelTone: Record<LogLine["level"], string> = {
  info: "text-foreground/80",
  warn: "text-amber-600 dark:text-amber-400",
  error: "text-red-600 dark:text-red-400",
};
const levelDot: Record<LogLine["level"], string> = {
  info: "bg-muted-foreground/40",
  warn: "bg-amber-500",
  error: "bg-red-500",
};

function fmtTime(ts: string) {
  const d = new Date(ts);
  if (isNaN(d.getTime())) return "";
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

const LogRow = React.memo(function LogRow({ line: l }: { line: LogLine }) {
  const body = l.tag && l.text.startsWith(`[${l.tag}]`) ? l.text.slice(l.tag.length + 2).trimStart() : l.text;
  return (
    <div className="flex items-start gap-2 px-1 py-0.5 hover:bg-muted/40">
      <span className={cn("mt-1.5 size-1.5 shrink-0 rounded-full", levelDot[l.level])} />
      <span className="shrink-0 tabular-nums text-muted-foreground">{fmtTime(l.ts)}</span>
      {l.tag && <span className="shrink-0 rounded bg-muted px-1 text-[10px] text-foreground/70">{l.tag}</span>}
      <span className={cn("min-w-0 whitespace-pre-wrap break-words", levelTone[l.level])}>{body}</span>
    </div>
  );
});

export default function LogsPage() {
  const [lines, setLines] = React.useState<LogLine[]>([]);
  const [q, setQ] = React.useState("");
  const [level, setLevel] = React.useState<"all" | LogLine["level"]>("all");
  const [paused, setPaused] = React.useState(false);
  const [loadingHistory, setLoadingHistory] = React.useState(false);
  const [hasMore, setHasMore] = React.useState(false);
  const bottom = React.useRef<HTMLDivElement>(null);
  const stick = React.useRef(true);
  const pausedRef = React.useRef(false);
  const pending = React.useRef<LogLine[]>([]);
  const historyRequest = React.useRef<AbortController | null>(null);
  React.useEffect(() => () => historyRequest.current?.abort(), []);
  pausedRef.current = paused;

  // Minimum db_id seen — used as the cursor for loading older history.
  const minDbId = React.useMemo(() => {
    let min = 0;
    for (const l of lines) {
      if (l.db_id && (min === 0 || l.db_id < min)) min = l.db_id;
    }
    return min;
  }, [lines]);

  // Live tail via SSE. on connect, replays whatever is in the ring (includes
  // DB-restored history from the last 100 rows written before restart).
  React.useEffect(() => {
    if (MOCK) {
      setLines(MOCK_LOGS);
      return;
    }
    const es = new EventSource(sseUrl("/api/logs/stream?since=0"));
    let timer: number | undefined;
    function flush() {
      window.clearTimeout(timer);
      timer = undefined;
      const batch = pending.current;
      pending.current = [];
      if (batch.length) setLines((prev) => appendLive(prev, batch));
    }
    es.onmessage = (e) => {
      if (pausedRef.current) return;
      try {
        const l = JSON.parse(e.data) as LogLine;
        if (!Number.isFinite(l?.seq) || typeof l.text !== "string") return;
        if (typeof l.tag !== "string") l.tag = "";
        pending.current.push(l);
        if (pending.current.length >= 256) flush();
        else timer ??= window.setTimeout(flush, 40);
      } catch {
        /* ignore malformed frame */
      }
    };
    return () => {
      window.clearTimeout(timer);
      pending.current = [];
      es.close();
    };
  }, []);

  // Mark "has more" once we have any db_id in view.
  React.useEffect(() => {
    setHasMore(minDbId > 1);
  }, [minDbId]);

  async function loadOlderHistory() {
    if (historyRequest.current) return;
    const controller = new AbortController();
    historyRequest.current = controller;
    setLoadingHistory(true);
    try {
      const params = minDbId > 0 ? `?before=${minDbId}&limit=200` : `?limit=200`;
      const res = await fetch(`/api/logs/history${params}`, { signal: controller.signal });
      if (!res.ok) return;
      const data = await res.json() as { items: LogLine[]; has_more: boolean };
      if (controller.signal.aborted) return;
      if (data.items?.length) {
        setLines((prev) => {
          const minSeq = prev.reduce((m, l) => Math.min(m, l.seq ?? 0), 0);
          const older = data.items.map((l, i) => ({
            ...l,
            seq: minSeq - data.items.length + i,
          }));
          // Prepend, dedup by db_id, cap at 5000.
          const merged = [...older, ...prev];
          const seen = new Set<number>();
          const deduped = merged.filter((l) => {
            if (!l.db_id) return true;
            if (seen.has(l.db_id)) return false;
            seen.add(l.db_id);
            return true;
          });
          const excess = Math.max(0, deduped.filter((l) => l.seq < 0).length - 2000);
          return excess ? deduped.slice(excess) : deduped;
        });
      }
      setHasMore(data.has_more ?? false);
    } catch (err) {
      if (!controller.signal.aborted) console.warn("日志历史加载失败", err);
    } finally {
      if (historyRequest.current === controller) {
        historyRequest.current = null;
        setLoadingHistory(false);
      }
    }
  }

  const filtered = React.useMemo(() => {
    const needle = q.trim().toLowerCase();
    if (!needle && level === "all") return lines;
    return lines.filter(
      (l) =>
        (level === "all" || l.level === level) &&
        (!needle || l.text.toLowerCase().includes(needle) || l.tag.toLowerCase().includes(needle)),
    );
  }, [lines, q, level]);

  const lastVisible = filtered.length > 0 ? filtered[filtered.length - 1] : null;
  const lastVisibleKey = lastVisible
    ? `${lastVisible.db_id && lastVisible.db_id > 0 ? `db-${lastVisible.db_id}` : `seq-${lastVisible.seq}`}:${lastVisible.ts}:${lastVisible.text.length}`
    : "";

  React.useEffect(() => {
    if (lastVisibleKey && stick.current && !paused) bottom.current?.scrollIntoView();
  }, [lastVisibleKey, paused]);

  const counts = React.useMemo(() => {
    let warn = 0,
      error = 0;
    for (const l of lines) {
      if (l.level === "warn") warn++;
      else if (l.level === "error") error++;
    }
    return { warn, error, total: lines.length };
  }, [lines]);

  return (
    <div className="ember-logs flex flex-1 flex-col gap-5">
      <div className="ember-heading">
        <h1 className="text-xl font-semibold tracking-tight">系统日志</h1>
        <p className="text-muted-foreground text-sm">按级别、标签或正文筛选实时记录。</p>
      </div>
      <div className="ember-reader">
        <div className="ember-tools flex flex-wrap items-center gap-2">
          <Input
            aria-label="筛选日志"
            placeholder="搜索正文或标签…"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            className="h-8 max-w-xs"
          />
          <div className="ember-levels flex flex-wrap gap-1">
            {(["all", "info", "warn", "error"] as const).map((lv) => (
              <Button
                key={lv}
                size="sm"
                aria-pressed={level === lv}
                variant={level === lv ? "default" : "ghost"}
                className="h-8"
                onClick={() => setLevel(lv)}
              >
                {{ all: "全部", info: "信息", warn: "警告", error: "错误" }[lv]}
              </Button>
            ))}
          </div>
          <Button
            size="sm"
            variant={paused ? "default" : "outline"}
            className="h-8"
            onClick={() => {
              const batch = pending.current;
              pending.current = [];
              if (batch.length) setLines((prev) => appendLive(prev, batch));
              pausedRef.current = !paused;
              setPaused(!paused);
            }}
          >
            {paused ? "已暂停" : "暂停"}
          </Button>
          <Button size="sm" variant="outline" className="h-8" onClick={() => {
            pending.current = [];
            historyRequest.current?.abort();
            historyRequest.current = null;
            setLoadingHistory(false);
            setHasMore(false);
            setLines([]);
          }}>
            清空
          </Button>
          <span className="ember-counts text-xs text-muted-foreground">
            {counts.total} 行 ·{" "}
            <span className="text-amber-600 dark:text-amber-400">{counts.warn} 警告</span> ·{" "}
            <span className="text-red-600 dark:text-red-400">{counts.error} 错误</span>
          </span>
        </div>

        <div
          onScroll={(e) => {
            const el = e.currentTarget;
            stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
          }}
          className="ember-stream overflow-auto p-3 font-mono text-xs leading-relaxed"
        >
          {hasMore && (lines.length < 2000 || lines[1999].seq >= 0) && (
            <div className="flex justify-center py-2">
              <Button
                size="sm"
                variant="outline"
                className="h-7 text-xs"
                disabled={loadingHistory}
                onClick={loadOlderHistory}
              >
                {loadingHistory ? "加载中…" : "加载更早日志"}
              </Button>
            </div>
          )}
          {filtered.length === 0 ? (
            <div className="ember-empty">
              <svg width="64" height="44" viewBox="0 0 64 44" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden="true">
                <rect x="5" y="4" width="54" height="36" rx="7" opacity=".35" />
                <path d="m16 16 6 6-6 6m13 0h15" />
              </svg>
              <strong>{lines.length ? "没有匹配的记录" : "暂无日志"}</strong>
              <span>{lines.length ? "试试其他关键词或级别。" : paused ? "已暂停接收。" : "收到新记录后将在这里显示。"}</span>
            </div>
          ) : (
            filtered.map((l, index) => (
              <LogRow
                key={l.db_id && l.db_id > 0 ? `db-${l.db_id}` : `seq-${l.seq}-${index}`}
                line={l}
              />
            ))
          )}
          <div ref={bottom} />
        </div>
      </div>
    </div>
  );
}
