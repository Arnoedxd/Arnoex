"use client";

import * as React from "react";

import { Link } from "react-router-dom";
import { CheckCircle2Icon, DownloadIcon, ExternalLinkIcon, KeyRoundIcon, RefreshCwIcon, ShieldCheckIcon, XCircleIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { http } from "@/lib/api";
import { shortHash } from "@/lib/trace-format";

interface AuditEvent {
  id: number;
  ts: string;
  event_type: string;
  actor: string;
  tool_name?: string;
  status?: string;
  intent_id?: number;
  run_id?: string;
  payload?: unknown;
  prev_hash?: string;
  event_hash?: string;
}

interface TraceData {
  task: { id: number; name: string; mode: string; status: string };
  policy: Record<string, unknown>;
  audit_events: AuditEvent[];
  audit_count: number;
  tool_journal: unknown[];
  journal_count: number;
  checkpoints: Array<{ id: number; ts: string; last_event_id: number; event_count: number; head_hash: string; key_id: string; signature: string }>;
  checkpoint_count: number;
  chain: { verified: boolean; events: number; head_hash?: string; reason?: string };
}

export function AuditTab({ taskId }: { taskId: string }) {
  const [trace, setTrace] = React.useState<TraceData | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [busy, setBusy] = React.useState("");

  const load = React.useCallback(async () => {
    if (!taskId) return;
    try {
      const data = await http<TraceData>(`/tasks/${encodeURIComponent(taskId)}/trace`);
      setTrace(data);
    } catch (err) {
      toast.error("加载任务审计失败：" + (err as Error).message);
    } finally {
      setLoading(false);
    }
  }, [taskId]);

  React.useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);

  const action = async (name: string, fn: () => Promise<void>) => {
    setBusy(name);
    try {
      await fn();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setBusy("");
    }
  };

  const verifyChain = () =>
    action("verify", async () => {
      const report = await http<{ verified: boolean; events: number; reason?: string }>("/audit/verify", { method: "POST" });
      if (report.verified) toast.success(`审计链校验通过（${report.events} 条）`);
      else toast.error(`审计链异常：${report.reason ?? "unknown"}`);
      await load();
    });

  const createCheckpoint = () =>
    action("checkpoint", async () => {
      const result = await http<{ created: boolean; checkpoint?: { id: number } }>("/audit/checkpoint", { method: "POST" });
      if (result.created) toast.success(`已创建签名检查点 #${result.checkpoint?.id ?? ""}`);
      else toast.error("当前审计链未通过校验，未创建检查点");
      await load();
    });

  const verifyCheckpoints = () =>
    action("verify-cp", async () => {
      const report = await http<{ verified: boolean; checkpoints: number; reason?: string }>("/audit/checkpoints/verify", { method: "POST" });
      if (report.verified) toast.success(`检查点校验通过（${report.checkpoints} 个）`);
      else toast.error(`检查点校验失败：${report.reason ?? "unknown"}`);
    });

  const exportTask = () =>
    action("export", async () => {
      const doc = await http<unknown>(`/tasks/${encodeURIComponent(taskId)}/export`);
      const blob = new Blob([JSON.stringify(doc, null, 2)], { type: "application/json" });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `arnoex-task-${taskId}-trace-export.json`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast.success("任务溯源包已导出");
    });

  if (loading) {
    return <div className="p-6 text-sm text-muted-foreground">正在加载任务审计数据…</div>;
  }
  if (!trace) {
    return (
      <div className="p-6 text-sm text-muted-foreground">
        无法加载审计数据。
        <Button variant="link" size="sm" onClick={() => void load()}>重试</Button>
      </div>
    );
  }

  const chainOk = trace.chain.verified === true;
  return (
    <div className="space-y-4 p-4 lg:p-6">
      <div className="flex flex-wrap items-center gap-2">
        <Badge variant="outline">{String(trace.policy.display_mode ?? trace.task.mode)}</Badge>
        <Badge variant={chainOk ? "default" : "destructive"} className="gap-1">
          {chainOk ? <CheckCircle2Icon className="size-3" /> : <XCircleIcon className="size-3" />}
          {chainOk ? "审计链有效" : "审计链异常"}
        </Badge>
        <span className="text-xs text-muted-foreground">
          事件 {trace.audit_count} · 工具日志 {trace.journal_count} · 检查点 {trace.checkpoint_count}
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <Button variant="outline" size="sm" onClick={() => void load()}>
            <RefreshCwIcon className="size-4" />刷新
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "verify"} onClick={() => void verifyChain()}>
            <ShieldCheckIcon className="size-4" />{busy === "verify" ? "校验中…" : "校验审计链"}
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "checkpoint"} onClick={() => void createCheckpoint()}>
            <KeyRoundIcon className="size-4" />{busy === "checkpoint" ? "签发中…" : "创建检查点"}
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "verify-cp"} onClick={() => void verifyCheckpoints()}>
            <ShieldCheckIcon className="size-4" />{busy === "verify-cp" ? "验签中…" : "校验检查点"}
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "export"} onClick={() => void exportTask()}>
            <DownloadIcon className="size-4" />导出溯源包
          </Button>
          <Button asChild variant="outline" size="sm">
            <Link to={`/system/trace?task=${encodeURIComponent(taskId)}`}>
              <ExternalLinkIcon className="size-4" />完整审计页
            </Link>
          </Button>
        </div>
      </div>

      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_340px]">
        <Card>
          <CardHeader className="pb-3">
            <CardTitle className="text-base">审计事件</CardTitle>
            <CardDescription>任务创建、工具调用、审批、复测、报告与发现事件；按 id 升序。</CardDescription>
          </CardHeader>
          <CardContent>
            {trace.audit_events.length === 0 ? (
              <div className="py-8 text-center text-sm text-muted-foreground">暂无审计事件</div>
            ) : (
              <div className="space-y-2">
                {trace.audit_events.map((event) => (
                  <details key={event.id} className="rounded-lg border p-3">
                    <summary className="flex cursor-pointer flex-wrap items-center gap-2 text-sm">
                      <span className="font-mono text-xs text-muted-foreground">#{event.id}</span>
                      <Badge variant="outline">{event.event_type}</Badge>
                      {event.tool_name && <Badge variant="secondary">{event.tool_name}</Badge>}
                      <span className="text-muted-foreground">{event.actor || "system"}</span>
                      <span className="ml-auto text-xs text-muted-foreground">{event.ts}</span>
                    </summary>
                    <div className="mt-3 grid gap-1 text-xs text-muted-foreground md:grid-cols-2">
                      <div>intent_id：{event.intent_id || "-"}</div>
                      <div>run_id：{event.run_id || "-"}</div>
                      <div>status：{event.status || "-"}</div>
                      <div>event_hash：{shortHash(event.event_hash)}</div>
                      <div>prev_hash：{shortHash(event.prev_hash)}</div>
                    </div>
                    <pre className="mt-3 max-h-56 overflow-auto rounded-md bg-muted p-3 text-xs">{JSON.stringify(event.payload, null, 2)}</pre>
                  </details>
                ))}
              </div>
            )}
          </CardContent>
        </Card>

        <div className="space-y-4">
          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="text-base">链状态</CardTitle>
              <CardDescription>全局哈希链校验结果</CardDescription>
            </CardHeader>
            <CardContent className="space-y-2 text-xs text-muted-foreground">
              <div>verified：{String(trace.chain.verified)}</div>
              <div>events：{trace.chain.events}</div>
              <div>head_hash：{shortHash(trace.chain.head_hash)}</div>
              {trace.chain.reason && <div>reason：{trace.chain.reason}</div>}
            </CardContent>
          </Card>
          <Card>
            <CardHeader className="pb-3">
              <CardTitle className="text-base">签名检查点</CardTitle>
              <CardDescription>最近 50 个</CardDescription>
            </CardHeader>
            <CardContent className="space-y-2">
              {trace.checkpoints.length === 0 ? (
                <div className="text-xs text-muted-foreground">暂无检查点</div>
              ) : (
                trace.checkpoints.map((cp) => (
                  <div key={cp.id} className="rounded-md border p-2 text-xs">
                    <div className="flex items-center gap-2">
                      <Badge variant="outline">#{cp.id}</Badge>
                      <span className="text-muted-foreground">事件 {cp.last_event_id} / {cp.event_count} 条</span>
                    </div>
                    <div className="mt-1 break-all text-muted-foreground">head {shortHash(cp.head_hash)}</div>
                    <div className="break-all text-muted-foreground">key {cp.key_id}</div>
                  </div>
                ))
              )}
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}
