"use client";

import * as React from "react";

import { Globe2, Pause, Play, PlugZap, RefreshCw, RotateCcw, Save, Send, Square, SquareX, Wrench } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Spinner } from "@/components/ui/spinner";
import { Switch } from "@/components/ui/switch";
import { api } from "@/lib/api";
import type { CYBActionResponse, CYBConfig, CYBItem, CYBItemsResponse, CYBMCPCallResult, CYBMCPTool, CYBOverview, CYBSyncResult, CYBTestResult } from "@/lib/types";

const KIND_TABS: Array<{ id: string; label: string }> = [
  { id: "fact", label: "事实" },
  { id: "hint", label: "提示" },
  { id: "finding", label: "发现" },
  { id: "asset", label: "资产" },
  { id: "task", label: "任务" },
  { id: "event", label: "事件" },
  { id: "log", label: "日志" },
  { id: "mcp", label: "MCP 工具" },
];

function fmtUnix(v?: number) {
  if (!v) return "—";
  const d = new Date(v * 1000);
  if (Number.isNaN(d.getTime())) return "—";
  return d.toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" });
}

function newKey() {
  return globalThis.crypto?.randomUUID?.() ?? `cyb-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

export default function CybPage() {
  const [cfg, setCfg] = React.useState<CYBConfig | null>(null);
  const [overview, setOverview] = React.useState<CYBOverview | null>(null);
  const [items, setItems] = React.useState<CYBItemsResponse | null>(null);
  const [kind, setKind] = React.useState("fact");
  const [query, setQuery] = React.useState("");
  const [appliedQuery, setAppliedQuery] = React.useState("");
  const [page, setPage] = React.useState(1);
  const [loading, setLoading] = React.useState(true);
  const [itemsLoading, setItemsLoading] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const [testing, setTesting] = React.useState(false);
  const [syncing, setSyncing] = React.useState(false);
  const [actionBusy, setActionBusy] = React.useState("");
  const [token, setToken] = React.useState("");
  const [testResult, setTestResult] = React.useState<CYBTestResult | null>(null);
  const [syncResult, setSyncResult] = React.useState<CYBSyncResult | null>(null);
  const [error, setError] = React.useState("");
  const [mcpTools, setMcpTools] = React.useState<CYBMCPTool[]>([]);
  const [mcpQuery, setMcpQuery] = React.useState("");
  const [mcpToolsLoading, setMcpToolsLoading] = React.useState(false);
  const [selectedTool, setSelectedTool] = React.useState<CYBMCPTool | null>(null);
  const [toolArgs, setToolArgs] = React.useState("{}");
  const [toolCalling, setToolCalling] = React.useState(false);
  const [toolResult, setToolResult] = React.useState<CYBMCPCallResult | null>(null);

  const loadConfigAndOverview = React.useCallback(async () => {
    setError("");
    try {
      const [c, o] = await Promise.all([api.cybConfig(), api.cybOverview()]);
      setCfg(c);
      setOverview(o);
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载 CYB 配置失败");
    } finally {
      setLoading(false);
    }
  }, []);

  const loadItems = React.useCallback(async (nextKind = kind, nextPage = page, nextQuery = appliedQuery) => {
    setItemsLoading(true);
    try {
      const r = await api.cybItems({ kind: nextKind, q: nextQuery, page: nextPage, page_size: 30 });
      setItems(r);
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载 CYB 记录失败");
    } finally {
      setItemsLoading(false);
    }
  }, [kind, page, appliedQuery]);

  React.useEffect(() => {
    void loadConfigAndOverview();
  }, [loadConfigAndOverview]);

  React.useEffect(() => {
    if (kind !== "mcp") void loadItems(kind, page, appliedQuery);
  }, [kind, page, appliedQuery, loadItems]);

  const loadMcpTools = React.useCallback(async (q = mcpQuery) => {
    setMcpToolsLoading(true);
    try {
      const r = await api.cybMcpTools(q.trim());
      setMcpTools(r.tools || []);
    } catch (e) {
      toast.error("加载 CYB MCP 工具失败：" + (e instanceof Error ? e.message : String(e)));
    } finally {
      setMcpToolsLoading(false);
    }
  }, [mcpQuery]);

  React.useEffect(() => {
    if (kind === "mcp" && (cfg?.adapter ?? "cyberstrike_mcp") === "cyberstrike_mcp" && mcpTools.length === 0) {
      void loadMcpTools("");
    }
  }, [kind, cfg?.adapter, mcpTools.length, loadMcpTools]);

  const saveConfig = async () => {
    if (!cfg) return;
    setSaving(true);
    try {
      const saved = await api.saveCybConfig({
        enabled: cfg.enabled,
        base_url: cfg.base_url,
        api_prefix: cfg.api_prefix,
        auth_type: cfg.auth_type,
        auth_header: cfg.auth_header,
        adapter: cfg.adapter,
        insecure: cfg.insecure,
        token: token.trim() || undefined,
      });
      setCfg(saved);
      setToken("");
      toast.success("CYB 连接配置已保存");
    } catch (e) {
      toast.error("保存失败：" + (e instanceof Error ? e.message : String(e)));
    } finally {
      setSaving(false);
    }
  };

  const testConnection = async () => {
    setTesting(true);
    setTestResult(null);
    try {
      const r = await api.testCyb();
      setTestResult(r);
      if (r.ok) toast.success(`CYB 连接正常（${r.latency_ms}ms）`);
      else toast.error(r.error || "CYB 连接测试失败");
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e);
      setTestResult({ ok: false, latency_ms: 0, error: message });
      toast.error("测试失败：" + message);
    } finally {
      setTesting(false);
    }
  };

  const syncNow = async () => {
    setSyncing(true);
    setSyncResult(null);
    try {
      const r = await api.syncCyb([]);
      setSyncResult(r);
      await loadConfigAndOverview();
      await loadItems(kind, page, appliedQuery);
      if (r.status === "succeeded") toast.success(`CYB 同步完成，共 ${Object.values(r.counts || {}).reduce((a, b) => a + b, 0)} 条`);
      else toast.warning(`CYB 同步${r.status === "partial" ? "部分成功" : "失败"}，请查看错误详情`);
    } catch (e) {
      toast.error("同步失败：" + (e instanceof Error ? e.message : String(e)));
    } finally {
      setSyncing(false);
    }
  };

  const runAction = async (action: string, item: CYBItem, params?: Record<string, unknown>) => {
    const target = item.external_id || item.id;
    if (!window.confirm(`确认对 CYB ${action}？\n对象：${item.title}\nID：${target}`)) return;
    setActionBusy(`${action}:${item.id}`);
    try {
      const r: CYBActionResponse = await api.cybAction(action, target, params ?? {}, newKey());
      if (r.ok) toast.success(`${action} 已提交（操作 #${r.operation_id}）`);
      else toast.error(`${action} 失败：${r.error || r.status}`);
      await loadItems(kind, page, appliedQuery);
    } catch (e) {
      toast.error(`${action} 失败：${(e as Error).message}`);
    } finally {
      setActionBusy("");
    }
  };

  const pushItem = (item: CYBItem) => {
    const action = `${item.kind}.push`;
    void runAction(action, item, {
      title: item.title,
      summary: item.summary,
      source: "arnoex",
      external_id: item.external_id,
      task_id: item.task_id,
      state: item.state,
      severity: item.severity,
    });
  };

  const callMcpTool = async () => {
    if (!selectedTool) return;
    let parsed: Record<string, unknown> = {};
    if (toolArgs.trim()) {
      try {
        parsed = JSON.parse(toolArgs) as Record<string, unknown>;
      } catch (e) {
        toast.error("参数不是合法 JSON：" + (e as Error).message);
        return;
      }
    }
    setToolCalling(true);
    setToolResult(null);
    try {
      const r = await api.cybMcpCall(selectedTool.name, parsed);
      setToolResult(r);
      if (r.ok) toast.success(`CYB 工具 ${selectedTool.name} 调用完成（${r.elapsed_ms}ms）`);
      else toast.error(`CYB 工具调用失败：${r.error || "未知错误"}`);
    } catch (e) {
      toast.error("调用失败：" + (e as Error).message);
    } finally {
      setToolCalling(false);
    }
  };

  if (loading && !cfg) {
    return <div className="flex items-center gap-2 p-6 text-sm text-muted-foreground"><Spinner />正在加载 CYB 联动…</div>;
  }

  const rc = overview?.remote_counts ?? {};
  const stats = [
    { label: "事实", value: (overview?.counts.facts ?? 0) + (rc.fact ?? 0), bridge: overview?.counts.facts ?? 0, remote: rc.fact ?? 0 },
    { label: "提示", value: (overview?.counts.hints ?? 0) + (rc.hint ?? 0), bridge: overview?.counts.hints ?? 0, remote: rc.hint ?? 0 },
    { label: "发现", value: (overview?.counts.findings ?? 0) + (rc.finding ?? 0), bridge: overview?.counts.findings ?? 0, remote: rc.finding ?? 0 },
    { label: "资产", value: (overview?.counts.assets ?? 0) + (rc.asset ?? 0), bridge: overview?.counts.assets ?? 0, remote: rc.asset ?? 0 },
    { label: "任务", value: rc.task ?? 0, bridge: 0, remote: rc.task ?? 0 },
    { label: "事件", value: rc.event ?? 0, bridge: 0, remote: rc.event ?? 0 },
  ];

  return (
    <div className="ember-dashboard flex min-w-0 flex-1 flex-col gap-4" aria-busy={loading || itemsLoading || syncing}>
      <header className="ember-page-head">
        <div>
          <div className="ember-page-kicker">ARNOEX / CYB LINK</div>
          <h1>CYB 联动</h1>
          <p className="ember-page-sub">
            手动配置 CYB 地址、同步远端内容，并按能力直接控制 CYB 任务或向远端推送数据。
          </p>
        </div>
        <div className="ember-page-status flex flex-wrap items-center gap-2">
          <span className="text-xs text-muted-foreground">
            最近同步：{overview?.last_synced_at ? new Date(overview.last_synced_at).toLocaleString("zh-CN") : "尚未同步"}
          </span>
          <Button type="button" size="sm" variant="outline" disabled={loading || syncing} onClick={() => void loadConfigAndOverview()}>
            <RefreshCw className={loading ? "size-3.5 animate-spin" : "size-3.5"} />刷新
          </Button>
          <Button type="button" size="sm" disabled={syncing || !cfg?.base_url || cfg?.adapter === "cyberstrike_mcp"} onClick={() => void syncNow()}>
            <PlugZap className="size-3.5" />{syncing ? "同步中…" : "立即同步"}
          </Button>
        </div>
      </header>

      {error && <div role="alert" className="text-xs text-destructive">{error}</div>}

      <Card>
        <CardHeader className="pb-3">
          <CardTitle className="flex items-center gap-2 text-base"><Globe2 className="size-4" />CYB 连接配置</CardTitle>
          <CardDescription>手动填写 CyberStrikeAI MCP 或通用 HTTP API 地址。凭据只保存在后端并掩码显示；浏览器不直接请求 CYB。</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4">
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
            <div className="grid gap-1.5">
              <Label htmlFor="cyb-adapter">连接适配器</Label>
              <Select value={cfg?.adapter ?? "cyberstrike_mcp"} onValueChange={(v) => cfg && setCfg({
                ...cfg,
                adapter: v,
                auth_type: v === "cyberstrike_mcp" && !cfg.auth_header ? "api_key" : cfg.auth_type,
                auth_header: v === "cyberstrike_mcp" && !cfg.auth_header ? "X-MCP-Token" : cfg.auth_header,
              })}>
                <SelectTrigger id="cyb-adapter"><SelectValue /></SelectTrigger>
                <SelectContent position="popper">
                  <SelectItem value="cyberstrike_mcp">CyberStrikeAI MCP（147 工具/控制）</SelectItem>
                  <SelectItem value="generic_http">通用 HTTP JSON API</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="cyb-enabled">启用直连</Label>
              <div className="flex h-9 items-center gap-2">
                <Switch id="cyb-enabled" checked={!!cfg?.enabled} onCheckedChange={(v) => cfg && setCfg({ ...cfg, enabled: v })} />
                <span className="text-xs text-muted-foreground">{cfg?.enabled ? "已启用" : "未启用"}</span>
              </div>
            </div>
            <div className="grid gap-1.5 md:col-span-2">
              <Label htmlFor="cyb-base-url">{cfg?.adapter === "cyberstrike_mcp" ? "CYB MCP 地址" : "CYB 地址"}</Label>
              <Input id="cyb-base-url" placeholder={cfg?.adapter === "cyberstrike_mcp" ? "http://127.0.0.1:8081/mcp" : "http://127.0.0.1:PORT"} value={cfg?.base_url ?? ""} onChange={(e) => cfg && setCfg({ ...cfg, base_url: e.target.value })} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="cyb-prefix">API 前缀（可选）</Label>
              <Input id="cyb-prefix" placeholder="api" value={cfg?.api_prefix ?? ""} onChange={(e) => cfg && setCfg({ ...cfg, api_prefix: e.target.value })} />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="cyb-auth">认证方式</Label>
              <Select value={cfg?.auth_type ?? "none"} onValueChange={(v) => cfg && setCfg({ ...cfg, auth_type: v })}>
                <SelectTrigger id="cyb-auth"><SelectValue /></SelectTrigger>
                <SelectContent position="popper">
                  <SelectItem value="none">无认证</SelectItem>
                  <SelectItem value="bearer">Bearer Token</SelectItem>
                  <SelectItem value="api_key">API Key 请求头</SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="cyb-token">访问凭据</Label>
              <Input id="cyb-token" type="password" autoComplete="new-password" placeholder={cfg?.token_configured ? "已配置，留空保持不变" : "填写 Token / API Key"} value={token} onChange={(e) => setToken(e.target.value)} />
            </div>
            {cfg?.auth_type === "api_key" && (
              <div className="grid gap-1.5">
                <Label htmlFor="cyb-auth-header">认证请求头</Label>
                <Input id="cyb-auth-header" placeholder="X-API-Key" value={cfg?.auth_header ?? ""} onChange={(e) => cfg && setCfg({ ...cfg, auth_header: e.target.value })} />
              </div>
            )}
            {cfg?.adapter === "cyberstrike_mcp" && (
              <div className="grid gap-1.5">
                <Label htmlFor="cyb-insecure">TLS 校验</Label>
                <div className="flex h-9 items-center gap-2">
                  <Switch id="cyb-insecure" checked={!cfg.insecure} onCheckedChange={(v) => cfg && setCfg({ ...cfg, insecure: !v })} />
                  <span className="text-xs text-muted-foreground">{cfg.insecure ? "跳过自签证书校验" : "校验证书"}</span>
                </div>
              </div>
            )}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button type="button" size="sm" onClick={() => void saveConfig()} disabled={saving}>
              <Save className="size-3.5" />{saving ? "保存中…" : "保存配置"}
            </Button>
            <Button type="button" size="sm" variant="outline" onClick={() => void testConnection()} disabled={testing || !cfg?.base_url}>
              {testing ? <Spinner /> : <PlugZap className="size-3.5" />}{testing ? "测试中…" : "测试连接"}
            </Button>
            <span className="text-xs text-muted-foreground">
              {cfg?.adapter === "cyberstrike_mcp"
                ? "测试会连接 CyberStrikeAI MCP 并读取工具清单；修改后先保存再测试。MCP 模式通过工具控制台查看资产/漏洞/任务并执行控制操作。"
                : "测试使用已保存配置；修改后先保存再测试。默认路径：/api/health、/api/tasks、/api/findings、/api/assets、/api/facts、/api/hints、/api/events。"}
            </span>
          </div>
          {testResult && (
            <div className={`rounded-md border p-3 text-xs ${testResult.ok ? "border-emerald-500/40 bg-emerald-500/5" : "border-destructive/40 bg-destructive/5"}`}>
              {testResult.ok ? (
                <>
                  <div className="font-medium">连接正常 · HTTP {testResult.status_code} · {testResult.latency_ms}ms</div>
                  <div className="mt-1 break-all text-muted-foreground">{testResult.url}</div>
                  {testResult.reply && <pre className="mt-2 max-h-40 overflow-auto whitespace-pre-wrap break-words">{testResult.reply}</pre>}
                </>
              ) : (
                <div className="break-words text-destructive">{testResult.error || "连接失败"}</div>
              )}
            </div>
          )}
        </CardContent>
      </Card>

      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:grid-cols-6">
        {stats.map((s) => (
          <div key={s.label} className="min-w-0 rounded-xl border bg-card px-3 py-2.5">
            <p className="truncate text-[11px] text-muted-foreground">{s.label}</p>
            <p className="mt-1 text-xl font-semibold leading-none tabular-nums">{s.value}</p>
            <p className="mt-1 text-[10px] text-muted-foreground">Bridge {s.bridge} · 远端 {s.remote}</p>
          </div>
        ))}
      </div>

      {syncResult && (
        <div className={`rounded-md border p-3 text-xs ${syncResult.status === "succeeded" ? "border-emerald-500/40 bg-emerald-500/5" : "border-amber-500/40 bg-amber-500/5"}`}>
          <div className="font-medium">本次同步 #{syncResult.id} · {syncResult.status} · {syncResult.elapsed_ms}ms</div>
          <div className="mt-1 flex flex-wrap gap-2 text-muted-foreground">
            {Object.entries(syncResult.counts || {}).map(([k, v]) => <span key={k}>{k}: {v}</span>)}
          </div>
          {syncResult.errors && syncResult.errors.length > 0 && (
            <ul className="mt-1 list-disc space-y-0.5 pl-4 text-destructive">
              {syncResult.errors.map((e, i) => <li key={i}>{e}</li>)}
            </ul>
          )}
        </div>
      )}

      {kind === "mcp" ? (
        <Card className="min-w-0 overflow-hidden">
          <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
            <div className="flex items-center gap-2 text-sm font-semibold"><Wrench className="size-4" />CyberStrikeAI MCP 工具控制台</div>
            <Badge variant="outline">{mcpTools.length} 个工具</Badge>
            <div className="ml-auto flex min-w-[260px] items-center gap-2">
              <Input value={mcpQuery} onChange={(e) => setMcpQuery(e.target.value)} placeholder="搜索工具名 / 描述，例如 batch_task / query_assets / webshell" onKeyDown={(e) => { if (e.key === "Enter") void loadMcpTools(mcpQuery); }} />
              <Button size="sm" variant="outline" onClick={() => void loadMcpTools(mcpQuery)}>搜索</Button>
              <Button size="sm" variant="outline" onClick={() => { setMcpQuery(""); void loadMcpTools(""); }}>刷新全部</Button>
            </div>
          </div>
          <div className="grid min-h-[420px] md:grid-cols-[minmax(220px,340px)_1fr]">
            <div className="max-h-[620px] overflow-auto border-b md:border-b-0 md:border-r">
              {mcpToolsLoading ? (
                <div className="flex items-center gap-2 p-4 text-xs text-muted-foreground"><Spinner />正在加载 CYB MCP 工具…</div>
              ) : mcpTools.length === 0 ? (
                <div className="p-4 text-xs text-muted-foreground">暂无工具。先保存 CYB MCP 地址与 X-MCP-Token，再刷新。</div>
              ) : (
                mcpTools.map((t) => (
                  <button key={t.name} type="button" onClick={() => { setSelectedTool(t); setToolArgs("{}"); setToolResult(null); }} className={`block w-full border-b px-3 py-2 text-left transition-colors hover:bg-muted/50 ${selectedTool?.name === t.name ? "bg-muted" : ""}`}>
                    <div className="truncate font-mono text-xs font-medium">{t.name}</div>
                    <div className="mt-0.5 line-clamp-2 text-[11px] leading-snug text-muted-foreground">{t.description}</div>
                  </button>
                ))
              )}
            </div>
            <div className="min-w-0 p-4">
              {selectedTool ? (
                <div className="grid gap-3">
                  <div>
                    <div className="break-all font-mono text-sm font-semibold">{selectedTool.name}</div>
                    <p className="mt-1 whitespace-pre-wrap text-xs leading-relaxed text-muted-foreground">{selectedTool.description}</p>
                  </div>
                  <div className="grid gap-1.5">
                    <Label htmlFor="cyb-mcp-args">参数 JSON</Label>
                    <textarea id="cyb-mcp-args" className="min-h-28 w-full rounded-md border bg-background p-2 font-mono text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring" value={toolArgs} onChange={(e) => setToolArgs(e.target.value)} spellCheck={false} />
                  </div>
                  {selectedTool.schema && (
                    <details className="text-xs text-muted-foreground">
                      <summary className="cursor-pointer select-none">查看参数 Schema</summary>
                      <pre className="mt-2 max-h-56 overflow-auto whitespace-pre-wrap break-all rounded bg-muted p-2 font-mono text-[11px]">{JSON.stringify(selectedTool.schema, null, 2)}</pre>
                    </details>
                  )}
                  <div className="flex flex-wrap items-center gap-2">
                    <Button size="sm" onClick={() => void callMcpTool()} disabled={toolCalling}>{toolCalling ? <Spinner /> : <Play className="size-3.5" />}{toolCalling ? "调用中…" : "调用 CYB 工具"}</Button>
                    <span className="text-xs text-muted-foreground">调用会记录到 CYB 操作记录；批量任务/WebShell/C2 等控制工具会直接作用于 CYB。</span>
                  </div>
                  {toolResult && (
                    <div className={`rounded-md border p-3 text-xs ${toolResult.ok ? "border-emerald-500/40 bg-emerald-500/5" : "border-destructive/40 bg-destructive/5"}`}>
                      <div className="flex flex-wrap items-center gap-2 font-medium">
                        <span>{toolResult.ok ? "调用成功" : "调用失败"}</span>
                        <span className="text-muted-foreground">操作 #{toolResult.operation_id} · {toolResult.elapsed_ms}ms</span>
                      </div>
                      {toolResult.error ? (
                        <pre className="mt-2 whitespace-pre-wrap break-words text-destructive">{toolResult.error}</pre>
                      ) : (
                        <pre className="mt-2 max-h-[420px] overflow-auto whitespace-pre-wrap break-words font-mono text-[11px] leading-relaxed">{toolResult.result}</pre>
                      )}
                    </div>
                  )}
                </div>
              ) : (
                <div className="flex h-full min-h-[320px] items-center justify-center text-sm text-muted-foreground">从左侧选择一个 CYB 工具查看描述、参数 Schema 并直接调用。</div>
              )}
            </div>
          </div>
        </Card>
      ) : (
      <Card className="min-w-0 overflow-hidden">
        <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
          {KIND_TABS.map((t) => (
            <Button key={t.id} type="button" size="sm" variant={kind === t.id ? "default" : "outline"} onClick={() => { setKind(t.id); setPage(1); }}>
              {t.label}
            </Button>
          ))}
          <div className="ml-auto flex min-w-[220px] items-center gap-2">
            <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="搜索标题 / 摘要 / ID" onKeyDown={(e) => { if (e.key === "Enter") { setPage(1); setAppliedQuery(query.trim()); } }} />
            <Button type="button" size="sm" variant="outline" onClick={() => { setPage(1); setAppliedQuery(query.trim()); }}>搜索</Button>
          </div>
        </div>
        <div className="flex items-center justify-between border-b px-4 py-2 text-xs text-muted-foreground">
          <span>{KIND_TABS.find((t) => t.id === kind)?.label ?? kind} · 共 {items?.total ?? 0} 条</span>
          <span>{itemsLoading ? "加载中…" : `第 ${items?.page ?? page} 页`}</span>
        </div>
        {!items || items.items.length === 0 ? (
          <div className="px-4 py-10 text-sm text-muted-foreground">
            {itemsLoading ? "正在加载…" : "当前分类暂无数据。配置 CYB 地址并点击「立即同步」，或查看已有 Bridge 镜像数据。"}
          </div>
        ) : (
          <ul className="divide-y">
            {items.items.map((item) => (
              <li key={item.id} className="flex min-w-0 flex-col gap-2 px-4 py-3">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge variant={item.source === "remote" ? "default" : "outline"} className="shrink-0">{item.source === "remote" ? "CYB 远端" : "Bridge"}</Badge>
                  <Badge variant="outline" className="shrink-0">{item.kind}</Badge>
                  {item.state && <Badge variant="secondary" className="shrink-0">{item.state}</Badge>}
                  {item.severity && <Badge variant="destructive" className="shrink-0">{item.severity}</Badge>}
                  <span className="ml-auto text-[11px] text-muted-foreground">{fmtUnix(item.updated_at || item.fetched_at)}</span>
                </div>
                <div className="min-w-0">
                  <p className="break-words text-sm font-medium" title={item.title}>{item.title}</p>
                  {item.summary && <p className="mt-1 line-clamp-3 break-words text-xs leading-relaxed text-muted-foreground">{item.summary}</p>}
                  <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-muted-foreground">
                    {item.external_id && <span>ID: {item.external_id}</span>}
                    {item.task_id && <span>任务: {item.task_id}</span>}
                    {item.task_name && <span>{item.task_name}</span>}
                  </p>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {item.source === "remote" && item.kind === "task" && item.external_id && (
                    <>
                      <Button size="sm" variant="outline" disabled={!!actionBusy} onClick={() => void runAction("task.start", item)}><Play className="size-3.5" />启动</Button>
                      <Button size="sm" variant="outline" disabled={!!actionBusy} onClick={() => void runAction("task.pause", item)}><Pause className="size-3.5" />暂停</Button>
                      <Button size="sm" variant="outline" disabled={!!actionBusy} onClick={() => void runAction("task.resume", item)}><RotateCcw className="size-3.5" />恢复</Button>
                      <Button size="sm" variant="outline" disabled={!!actionBusy} onClick={() => void runAction("task.stop", item)}><Square className="size-3.5" />停止</Button>
                      <Button size="sm" variant="destructive" disabled={!!actionBusy} onClick={() => void runAction("task.cancel", item)}><SquareX className="size-3.5" />取消</Button>
                      <Button size="sm" variant="outline" disabled={!!actionBusy} onClick={() => void runAction("task.scan", item)}><RefreshCw className="size-3.5" />触发扫描</Button>
                    </>
                  )}
                  {item.source === "bridge" && ["finding", "asset", "hint"].includes(item.kind) && (
                    <Button size="sm" variant="outline" disabled={!!actionBusy} onClick={() => pushItem(item)}><Send className="size-3.5" />推送 CYB</Button>
                  )}
                  {actionBusy.endsWith(":" + item.id) && <span className="text-xs text-muted-foreground">操作中…</span>}
                </div>
              </li>
            ))}
          </ul>
        )}
        <div className="flex items-center justify-end gap-2 border-t px-4 py-3">
          <Button size="sm" variant="outline" disabled={(items?.page ?? 1) <= 1 || itemsLoading} onClick={() => setPage((p) => Math.max(1, p - 1))}>上一页</Button>
          <span className="text-xs text-muted-foreground">{(items?.page ?? 1)} / {Math.max(1, Math.ceil((items?.total ?? 0) / (items?.page_size ?? 30)))}</span>
          <Button size="sm" variant="outline" disabled={itemsLoading || (items?.page ?? 1) * (items?.page_size ?? 30) >= (items?.total ?? 0)} onClick={() => setPage((p) => p + 1)}>下一页</Button>
        </div>
      </Card>
      )}
    </div>
  );
}
