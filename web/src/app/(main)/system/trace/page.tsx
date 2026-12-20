"use client";

import * as React from "react";

import { useSearchParams } from "react-router-dom";

import {
  CheckCircle2Icon,
  DownloadIcon,
  KeyRoundIcon,
  RefreshCwIcon,
  ShieldCheckIcon,
  XCircleIcon,
} from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { api, http } from "@/lib/api";
import { auth } from "@/lib/auth";
import { matchesAuditEvent, shortHash } from "@/lib/trace-format";
import type { Task } from "@/lib/types";

interface AuditEvent {
  id: number;
  ts: string;
  task_id: number;
  task_mode: string;
  event_type: string;
  actor: string;
  intent_id?: number;
  run_id?: string;
  tool_call_id?: string;
  tool_name?: string;
  status?: string;
  payload?: unknown;
  payload_sha256?: string;
  prev_hash?: string;
  event_hash?: string;
}

interface ToolJournalEntry {
  id: number;
  intent_id: number;
  run_id: string;
  call_id: string;
  tool_name: string;
  status: string;
  is_error: boolean;
  worker: string;
  side_effect: boolean;
  started_at: string;
  finished_at?: string;
  output_preview?: string;
}

interface AuditCheckpoint {
  id: number;
  ts: string;
  last_event_id: number;
  event_count: number;
  head_hash: string;
  key_id: string;
  version: number;
  signature: string;
}

interface AuditChainReport {
  verified: boolean;
  events: number;
  first_id?: number;
  last_id?: number;
  head_hash?: string;
  broken_at_id?: number;
  reason?: string;
}

interface TraceResponse {
  task: { id: number; name: string; mode: string; status: string; description: string; goal: string; created_at: string };
  policy: Record<string, unknown>;
  audit_events: AuditEvent[];
  audit_count: number;
  tool_journal: ToolJournalEntry[];
  journal_count: number;
  checkpoints: AuditCheckpoint[];
  checkpoint_count: number;
  policy_snapshot?: {
    policy_version: number;
    mode: string;
    intranet_content: boolean;
    external_web_attack: boolean;
    persistent_session: boolean;
    tunnel_lateral_domain: boolean;
  } | null;
  chain: AuditChainReport;
}

interface ModePolicyResponse {
  policy_version: number;
  modes: Array<Record<string, unknown>>;
}

interface ToolCapability {
  tool_key: string;
  domain: string;
  required_mode: string;
  note?: string;
  updated_at: string;
}

interface CapabilityResponse {
  count: number;
  capabilities: ToolCapability[];
  standard_tools?: Array<{
    name: string;
    domain: string;
    required_mode: string;
    description: string;
    category?: string;
    risk_level?: string;
    default_enabled?: boolean;
    default_required_mode?: string;
    effective_enabled?: boolean;
    note?: string;
  }>;
}

function downloadJson(value: unknown, filename: string) {
  downloadBlob(new Blob([JSON.stringify(value, null, 2)], { type: "application/json" }), filename);
}

function downloadBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export default function TracePage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const requestedTask = searchParams.get("task") ?? "";
  const [tasks, setTasks] = React.useState<Task[]>([]);
  const [taskId, setTaskId] = React.useState("");
  const [trace, setTrace] = React.useState<TraceResponse | null>(null);
  const [policy, setPolicy] = React.useState<ModePolicyResponse | null>(null);
  const [capabilities, setCapabilities] = React.useState<ToolCapability[]>([]);
  const [standardTools, setStandardTools] = React.useState<NonNullable<CapabilityResponse["standard_tools"]>>([]);
  const [loading, setLoading] = React.useState(true);
  const [busy, setBusy] = React.useState("");
  const [lastCheckpointVerify, setLastCheckpointVerify] = React.useState<Record<string, unknown> | null>(null);
  const [capKey, setCapKey] = React.useState("");
  const [capDomain, setCapDomain] = React.useState("external");
  const [capMode, setCapMode] = React.useState("shell");
  const [capNote, setCapNote] = React.useState("");
  const [eventFilter, setEventFilter] = React.useState(() => searchParams.get("event_filter") ?? "");
  const [eventSince, setEventSince] = React.useState(() => searchParams.get("event_since") ?? "");
  const [eventUntil, setEventUntil] = React.useState(() => searchParams.get("event_until") ?? "");
  const [extraEvents, setExtraEvents] = React.useState<AuditEvent[]>([]);
  const [hasMoreEvents, setHasMoreEvents] = React.useState(false);
  const [loadingMoreEvents, setLoadingMoreEvents] = React.useState(false);
  const [extraCheckpoints, setExtraCheckpoints] = React.useState<AuditCheckpoint[]>([]);
  const [hasMoreCheckpoints, setHasMoreCheckpoints] = React.useState(false);
  const [loadingMoreCheckpoints, setLoadingMoreCheckpoints] = React.useState(false);
  const [checkpointFilter, setCheckpointFilter] = React.useState(() => searchParams.get("cp_filter") ?? "");
  const [cpSince, setCpSince] = React.useState(() => searchParams.get("cp_since") ?? "");
  const [cpUntil, setCpUntil] = React.useState(() => searchParams.get("cp_until") ?? "");
  const [globalEvents, setGlobalEvents] = React.useState<AuditEvent[]>([]);
  const [globalAfter, setGlobalAfter] = React.useState(0);
  const [globalHasMore, setGlobalHasMore] = React.useState(false);
  const [globalLoading, setGlobalLoading] = React.useState(false);
  const [globalFilter, setGlobalFilter] = React.useState(() => searchParams.get("global_filter") ?? "");
  const [globalEventType, setGlobalEventType] = React.useState(() => searchParams.get("g_event_type") ?? "");
  const [globalActor, setGlobalActor] = React.useState(() => searchParams.get("g_actor") ?? "");
  const [globalStatus, setGlobalStatus] = React.useState(() => searchParams.get("g_status") ?? "");
  const [globalSince, setGlobalSince] = React.useState(() => searchParams.get("g_since") ?? "");
  const [globalUntil, setGlobalUntil] = React.useState(() => searchParams.get("g_until") ?? "");

  const loadTrace = React.useCallback(async (id: string) => {
    if (!id) {
      setTrace(null);
      return;
    }
    try {
      const data = await http<TraceResponse>(`/tasks/${encodeURIComponent(id)}/trace`);
      setTrace(data);
      setExtraEvents([]);
      setHasMoreEvents((data.audit_events?.length ?? 0) >= 200);
      setExtraCheckpoints([]);
      setHasMoreCheckpoints((data.checkpoints?.length ?? 0) >= 50);
    } catch (err) {
      toast.error("加载溯源数据失败：" + (err as Error).message);
    }
  }, []);

  const refreshCapabilities = React.useCallback(async () => {
    try {
      const data = await http<CapabilityResponse>("/security/tool-capabilities");
      setCapabilities(data.capabilities ?? []);
      setStandardTools(data.standard_tools ?? []);
    } catch (err) {
      toast.error("加载工具能力失败：" + (err as Error).message);
    }
  }, []);

  const bootstrap = React.useCallback(async () => {
    setLoading(true);
    try {
      const [taskResult, policyResult] = await Promise.all([
        api.tasks(),
        http<ModePolicyResponse>("/security/mode-policy"),
      ]);
      setTasks(taskResult.tasks ?? []);
      setPolicy(policyResult);
      const initial = requestedTask || taskId || taskResult.tasks?.[0]?.id || "";
      if (initial) {
        setTaskId(initial);
        await loadTrace(initial);
      }
      await refreshCapabilities();
    } catch (err) {
      toast.error("加载追溯中心失败：" + (err as Error).message);
    } finally {
      setLoading(false);
    }
  }, [loadTrace, refreshCapabilities, taskId]);

  React.useEffect(() => {
    void bootstrap();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const selectTask = async (id: string) => {
    setTaskId(id);
    setLastCheckpointVerify(null);
    const params = new URLSearchParams(searchParams);
    if (id) params.set("task", id);
    else params.delete("task");
    setSearchParams(params, { replace: true });
    await loadTrace(id);
  };

  const updateFilters = (
    nextEventFilter: string,
    nextCheckpointFilter: string,
    nextSince: string = eventSince,
    nextUntil: string = eventUntil,
    nextCpSince: string = cpSince,
    nextCpUntil: string = cpUntil,
    nextGlobalFilter: string = globalFilter,
  ) => {
    const params = new URLSearchParams(searchParams);
    if (nextEventFilter) params.set("event_filter", nextEventFilter);
    else params.delete("event_filter");
    if (nextCheckpointFilter) params.set("cp_filter", nextCheckpointFilter);
    else params.delete("cp_filter");
    if (nextSince) params.set("event_since", nextSince);
    else params.delete("event_since");
    if (nextUntil) params.set("event_until", nextUntil);
    else params.delete("event_until");
    if (nextCpSince) params.set("cp_since", nextCpSince);
    else params.delete("cp_since");
    if (nextCpUntil) params.set("cp_until", nextCpUntil);
    else params.delete("cp_until");
    if (nextGlobalFilter) params.set("global_filter", nextGlobalFilter);
    else params.delete("global_filter");
    setSearchParams(params, { replace: true });
  };

  const runAction = async (name: string, action: () => Promise<void>) => {
    setBusy(name);
    try {
      await action();
    } catch (err) {
      toast.error((err as Error).message);
    } finally {
      setBusy("");
    }
  };

  const verifyChain = () =>
    runAction("verify", async () => {
      const report = await http<AuditChainReport>("/audit/verify", { method: "POST" });
      if (report.verified) toast.success(`审计链校验通过（${report.events} 条）`);
      else toast.error(`审计链异常：${report.reason ?? "unknown"}`);
      if (taskId) await loadTrace(taskId);
    });

  const createCheckpoint = () =>
    runAction("checkpoint", async () => {
      const result = await http<{ created: boolean; checkpoint?: AuditCheckpoint }>("/audit/checkpoint", { method: "POST" });
      if (result.created) toast.success(`已创建签名检查点 #${result.checkpoint?.id ?? ""}`);
      else toast.error("当前审计链未通过校验，未创建检查点");
      if (taskId) await loadTrace(taskId);
    });

  const verifyCheckpoints = () =>
    runAction("verify-checkpoint", async () => {
      const report = await http<Record<string, unknown>>("/audit/checkpoints/verify", { method: "POST" });
      setLastCheckpointVerify(report);
      if (report.verified) toast.success("检查点校验通过");
      else toast.error(`检查点校验失败：${String(report.reason ?? "unknown")}`);
    });

  const exportLedger = () =>
    runAction("export-ledger", async () => {
      const doc = await http<unknown>("/audit/export");
      downloadJson(doc, "arnoex-audit-ledger-export.json");
      toast.success("已导出全量审计账本");
    });

  const exportLedgerZip = () =>
    runAction("export-ledger-zip", async () => {
      const token = auth.getToken();
      const response = await fetch("/api/audit/export.zip", {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!response.ok) throw new Error(`导出失败：${response.status}`);
      downloadBlob(await response.blob(), "arnoex-audit-ledger.zip");
      toast.success("已导出全量审计账本 ZIP");
    });

  const exportGlobalEventsCsv = () =>
    runAction("export-global-csv", async () => {
      const token = auth.getToken();
      const params = new URLSearchParams();
      if (globalEventType) params.set("event_type", globalEventType);
      if (globalActor) params.set("actor", globalActor);
      if (globalStatus) params.set("status", globalStatus);
      if (globalSince) params.set("since", new Date(globalSince).toISOString());
      if (globalUntil) params.set("until", new Date(globalUntil).toISOString());
      const query = params.toString();
      const response = await fetch(`/api/audit/events.csv${query ? `?${query}` : ""}`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!response.ok) throw new Error(`导出失败：${response.status}`);
      downloadBlob(await response.blob(), "arnoex-audit-events.csv");
      toast.success("已导出全局审计事件 CSV");
    });

  const exportTaskEventsCsv = () =>
    runAction("export-task-csv", async () => {
      if (!taskId) return;
      const token = auth.getToken();
      const response = await fetch(`/api/tasks/${encodeURIComponent(taskId)}/audit.csv`, {
        headers: token ? { Authorization: `Bearer ${token}` } : {},
      });
      if (!response.ok) throw new Error(`导出失败：${response.status}`);
      downloadBlob(await response.blob(), `arnoex-task-${taskId}-audit.csv`);
      toast.success("已导出任务事件 CSV");
    });

  const exportTask = () =>
    runAction("export-task", async () => {
      if (!taskId) return;
      const doc = await http<unknown>(`/tasks/${encodeURIComponent(taskId)}/export`);
      downloadJson(doc, `arnoex-task-${taskId}-trace-export.json`);
      toast.success("已导出任务溯源包");
    });

  const saveCapability = () =>
    runAction("save-capability", async () => {
      if (!capKey.trim()) {
        toast.error("tool_key 不能为空");
        return;
      }
      await http(`/security/tool-capabilities/${encodeURIComponent(capKey.trim())}`, {
        method: "PUT",
        body: JSON.stringify({ domain: capDomain.trim() || "external", required_mode: capMode, note: capNote }),
      });
      toast.success("工具能力分类已保存");
      setCapKey("");
      setCapNote("");
      await refreshCapabilities();
    });

  const allEvents = React.useMemo(() => {
    const seen = new Set<number>();
    return [...(trace?.audit_events ?? []), ...extraEvents].filter((event) => {
      if (seen.has(event.id)) return false;
      seen.add(event.id);
      return true;
    });
  }, [extraEvents, trace]);

  const loadMoreEvents = async () => {
    if (!taskId || loadingMoreEvents) return;
    const after = allEvents.length > 0 ? allEvents[allEvents.length - 1].id : 0;
    setLoadingMoreEvents(true);
    try {
      const data = await http<{ events: AuditEvent[]; next_after: number }>(
        `/tasks/${encodeURIComponent(taskId)}/audit?after=${after}&limit=200`,
      );
      const incoming = data.events ?? [];
      setExtraEvents((prev) => [...prev, ...incoming]);
      setHasMoreEvents(incoming.length >= 200);
    } catch (err) {
      toast.error("加载更多审计事件失败：" + (err as Error).message);
    } finally {
      setLoadingMoreEvents(false);
    }
  };

  const allCheckpoints = React.useMemo(() => {
    const seen = new Set<number>();
    return [...(trace?.checkpoints ?? []), ...extraCheckpoints].filter((cp) => {
      if (seen.has(cp.id)) return false;
      seen.add(cp.id);
      return true;
    });
  }, [extraCheckpoints, trace]);
  const visibleCheckpoints = React.useMemo(() => {
    const needle = checkpointFilter.trim().toLowerCase();
    const sinceMs = cpSince ? new Date(cpSince).getTime() : Number.NaN;
    const untilMs = cpUntil ? new Date(cpUntil).getTime() : Number.NaN;
    return allCheckpoints.filter((cp) => {
      if (needle) {
        const matches = [String(cp.id), cp.ts, cp.head_hash, cp.key_id, cp.signature, String(cp.last_event_id), String(cp.event_count)]
          .some((value) => value.toLowerCase().includes(needle));
        if (!matches) return false;
      }
      const ts = new Date(cp.ts).getTime();
      if (Number.isFinite(sinceMs) && Number.isFinite(ts) && ts < sinceMs) return false;
      if (Number.isFinite(untilMs) && Number.isFinite(ts) && ts > untilMs) return false;
      return true;
    });
  }, [allCheckpoints, checkpointFilter, cpSince, cpUntil]);

  const loadMoreCheckpoints = async () => {
    if (loadingMoreCheckpoints) return;
    const after = allCheckpoints.length > 0 ? allCheckpoints[allCheckpoints.length - 1].id : 0;
    setLoadingMoreCheckpoints(true);
    try {
      const data = await http<{ checkpoints: AuditCheckpoint[]; next_after: number }>(
        `/audit/checkpoints?after=${after}&limit=50`,
      );
      const incoming = data.checkpoints ?? [];
      setExtraCheckpoints((prev) => [...prev, ...incoming]);
      setHasMoreCheckpoints(incoming.length >= 50);
    } catch (err) {
      toast.error("加载更多检查点失败：" + (err as Error).message);
    } finally {
      setLoadingMoreCheckpoints(false);
    }
  };

  const chainOk = trace?.chain.verified === true;
  const visibleEvents = React.useMemo(() => {
    const sinceMs = eventSince ? new Date(eventSince).getTime() : Number.NaN;
    const untilMs = eventUntil ? new Date(eventUntil).getTime() : Number.NaN;
    return allEvents.filter((event) => {
      if (!matchesAuditEvent(event, eventFilter)) return false;
      const ts = new Date(event.ts).getTime();
      if (Number.isFinite(sinceMs) && Number.isFinite(ts) && ts < sinceMs) return false;
      if (Number.isFinite(untilMs) && Number.isFinite(ts) && ts > untilMs) return false;
      return true;
    });
  }, [allEvents, eventFilter, eventSince, eventUntil]);
  const eventTypes = React.useMemo(
    () => Array.from(new Set(allEvents.map((event) => event.event_type))).sort(),
    [allEvents],
  );
  const visibleGlobalEvents = React.useMemo(
    () => globalEvents.filter((event) => matchesAuditEvent(event, globalFilter)),
    [globalEvents, globalFilter],
  );

  const loadGlobalEvents = async (reset: boolean) => {
    if (!reset && globalLoading) return;
    setGlobalLoading(true);
    try {
      const after = reset ? 0 : globalAfter;
      const params = new URLSearchParams({ after: String(after), limit: "200" });
      if (globalEventType) params.set("event_type", globalEventType);
      if (globalActor) params.set("actor", globalActor);
      if (globalStatus) params.set("status", globalStatus);
      if (globalSince) params.set("since", new Date(globalSince).toISOString());
      if (globalUntil) params.set("until", new Date(globalUntil).toISOString());
      const data = await http<{ events: AuditEvent[]; next_after: number }>(
        `/audit/events?${params.toString()}`,
      );
      const incoming = data.events ?? [];
      setGlobalEvents((prev) => (reset ? incoming : [...prev, ...incoming]));
      setGlobalAfter(data.next_after ?? after);
      setGlobalHasMore(incoming.length >= 200);
    } catch (err) {
      toast.error("加载全局审计事件失败：" + (err as Error).message);
    } finally {
      setGlobalLoading(false);
    }
  };

  React.useEffect(() => {
    void loadGlobalEvents(true);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [globalEventType, globalActor, globalStatus, globalSince, globalUntil]);

  const updateGlobalExact = (
    nextType: string,
    nextActor: string,
    nextStatus: string,
    nextSince: string = globalSince,
    nextUntil: string = globalUntil,
  ) => {
    const params = new URLSearchParams(searchParams);
    if (nextType) params.set("g_event_type", nextType);
    else params.delete("g_event_type");
    if (nextActor) params.set("g_actor", nextActor);
    else params.delete("g_actor");
    if (nextStatus) params.set("g_status", nextStatus);
    else params.delete("g_status");
    if (nextSince) params.set("g_since", nextSince);
    else params.delete("g_since");
    if (nextUntil) params.set("g_until", nextUntil);
    else params.delete("g_until");
    setSearchParams(params, { replace: true });
  };

  return (
    <div className="space-y-6 p-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="flex items-center gap-2 text-xl font-semibold tracking-tight">
            <ShieldCheckIcon className="size-5" />
            审计与溯源
          </h1>
          <p className="mt-1 max-w-3xl text-sm text-muted-foreground">
            查看任务审计事件链、工具执行日志、签名检查点、模式策略与工具能力分类；支持导出任务溯源包和全量审计账本。
          </p>
        </div>
        <Badge variant="outline">
          Policy v{policy?.policy_version ?? "-"}
        </Badge>
      </div>

      <Card>
        <CardHeader className="pb-3">
          <CardTitle className="text-base">任务与操作</CardTitle>
          <CardDescription>选择任务查看 trace；所有写操作均经过后端鉴权与审计。</CardDescription>
        </CardHeader>
        <CardContent className="flex flex-wrap items-end gap-3">
          <div className="min-w-[260px] space-y-2">
            <Label htmlFor="trace-task">任务</Label>
            <Select value={taskId} onValueChange={(v) => void selectTask(v)} disabled={loading || tasks.length === 0}>
              <SelectTrigger id="trace-task">
                <SelectValue placeholder={tasks.length ? "选择任务" : "暂无任务"} />
              </SelectTrigger>
              <SelectContent>
                {tasks.map((task) => (
                  <SelectItem key={task.id} value={task.id}>
                    #{task.id} {task.name || task.description || "未命名任务"}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <Button variant="outline" size="sm" disabled={loading || !taskId} onClick={() => void loadTrace(taskId)}>
            <RefreshCwIcon className="size-4" />
            刷新任务
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "verify"} onClick={() => void verifyChain()}>
            {chainOk ? <CheckCircle2Icon className="size-4" /> : <XCircleIcon className="size-4" />}
            {busy === "verify" ? "校验中…" : "校验审计链"}
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "checkpoint"} onClick={() => void createCheckpoint()}>
            <KeyRoundIcon className="size-4" />
            {busy === "checkpoint" ? "签发中…" : "创建签名检查点"}
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "verify-checkpoint"} onClick={() => void verifyCheckpoints()}>
            <ShieldCheckIcon className="size-4" />
            {busy === "verify-checkpoint" ? "验签中…" : "校验检查点"}
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "export-task" || !taskId} onClick={() => void exportTask()}>
            <DownloadIcon className="size-4" />
            导出任务溯源包
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "export-ledger"} onClick={() => void exportLedger()}>
            <DownloadIcon className="size-4" />
            {busy === "export-ledger" ? "导出中…" : "导出全量审计账本"}
          </Button>
          <Button variant="outline" size="sm" disabled={busy === "export-ledger-zip"} onClick={() => void exportLedgerZip()}>
            <DownloadIcon className="size-4" />
            {busy === "export-ledger-zip" ? "打包中…" : "导出全量账本 ZIP"}
          </Button>
        </CardContent>
      </Card>

      {lastCheckpointVerify && (
        <Card>
          <CardHeader className="pb-2">
            <CardTitle className="text-sm">检查点独立验签结果</CardTitle>
          </CardHeader>
          <CardContent>
            <pre className="max-h-48 overflow-auto rounded-md bg-muted p-3 text-xs">{JSON.stringify(lastCheckpointVerify, null, 2)}</pre>
          </CardContent>
        </Card>
      )}

      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-5">
        <Card>
          <CardHeader className="pb-1">
            <CardDescription>任务模式</CardDescription>
            <CardTitle className="text-lg">{trace ? String(trace.policy.display_mode ?? trace.task.mode) : "-"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardDescription>审计事件</CardDescription>
            <CardTitle className="text-lg">{trace?.audit_count ?? "-"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardDescription>工具日志</CardDescription>
            <CardTitle className="text-lg">{trace?.journal_count ?? "-"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardDescription>签名检查点</CardDescription>
            <CardTitle className="text-lg">{trace ? allCheckpoints.length : "-"}</CardTitle>
          </CardHeader>
        </Card>
        <Card>
          <CardHeader className="pb-1">
            <CardDescription>审计链状态</CardDescription>
            <CardTitle className={`flex items-center gap-1 text-lg ${chainOk ? "text-emerald-600 dark:text-emerald-400" : "text-red-600 dark:text-red-400"}`}>
              {chainOk ? <CheckCircle2Icon className="size-4" /> : <XCircleIcon className="size-4" />}
              {trace ? (chainOk ? "有效" : "异常") : "-"}
            </CardTitle>
          </CardHeader>
        </Card>
      </div>

      <Tabs defaultValue="events" className="space-y-4">
        <TabsList>
          <TabsTrigger value="events">审计事件</TabsTrigger>
          <TabsTrigger value="global">全局事件</TabsTrigger>
          <TabsTrigger value="journal">工具日志</TabsTrigger>
          <TabsTrigger value="checkpoints">检查点</TabsTrigger>
          <TabsTrigger value="policy">模式与能力</TabsTrigger>
        </TabsList>

        <TabsContent value="events">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">任务审计事件链</CardTitle>
              <CardDescription>
                全链校验：{trace?.chain.head_hash ? shortHash(trace.chain.head_hash) : "-"}；事件按 id 升序显示。
              </CardDescription>
            </CardHeader>
            <CardContent>
              <div className="mb-3 flex flex-wrap items-center gap-2">
                <Input
                  aria-label="筛选审计事件"
                  placeholder="按事件类型 / 工具 / actor / status 筛选…"
                  value={eventFilter}
                  onChange={(e) => {
                    const next = e.target.value;
                    setEventFilter(next);
                    updateFilters(next, checkpointFilter);
                  }}
                  className="max-w-sm"
                />
                <Input
                  type="datetime-local"
                  aria-label="审计事件起始时间"
                  value={eventSince}
                  onChange={(e) => {
                    const next = e.target.value;
                    setEventSince(next);
                    updateFilters(eventFilter, checkpointFilter, next, eventUntil);
                  }}
                  className="w-52"
                />
                <Input
                  type="datetime-local"
                  aria-label="审计事件结束时间"
                  value={eventUntil}
                  onChange={(e) => {
                    const next = e.target.value;
                    setEventUntil(next);
                    updateFilters(eventFilter, checkpointFilter, eventSince, next);
                  }}
                  className="w-52"
                />
                <span className="text-xs text-muted-foreground">已加载 {allEvents.length} 条审计事件</span>
                <Button size="sm" variant="outline" disabled={busy === "export-task-csv" || !taskId} onClick={() => void exportTaskEventsCsv()}>
                  {busy === "export-task-csv" ? "导出中…" : "导出任务事件 CSV"}
                </Button>
                {hasMoreEvents && (
                  <Button size="sm" variant="outline" disabled={loadingMoreEvents} onClick={() => void loadMoreEvents()}>
                    {loadingMoreEvents ? "加载中…" : "加载更多"}
                  </Button>
                )}
              </div>
              {eventTypes.length > 0 && (
                <div className="mb-3 flex flex-wrap items-center gap-1">
                  <Button
                    size="sm"
                    variant={eventFilter === "" ? "default" : "ghost"}
                    className="h-7 text-xs"
                    onClick={() => {
                      setEventFilter("");
                      updateFilters("", checkpointFilter);
                    }}
                  >
                    全部
                  </Button>
                  {eventTypes.map((eventType) => (
                    <Button
                      key={eventType}
                      size="sm"
                      variant={eventFilter === eventType ? "default" : "outline"}
                      className="h-7 font-mono text-xs"
                      onClick={() => {
                        const next = eventFilter === eventType ? "" : eventType;
                        setEventFilter(next);
                        updateFilters(next, checkpointFilter);
                      }}
                    >
                      {eventType}
                    </Button>
                  ))}
                </div>
              )}
              {!trace || visibleEvents.length === 0 ? (
                <div className="py-8 text-center text-sm text-muted-foreground">{trace ? "没有匹配的审计事件" : "暂无审计事件"}</div>
              ) : (
                <div className="space-y-2">
                  {visibleEvents.map((event) => (
                    <details key={event.id} className="rounded-lg border p-3">
                      <summary className="flex cursor-pointer flex-wrap items-center gap-2 text-sm">
                        <span className="font-mono text-xs text-muted-foreground">#{event.id}</span>
                        <Badge variant="outline">{event.event_type}</Badge>
                        {event.tool_name && <Badge variant="secondary">{event.tool_name}</Badge>}
                        <span className="text-muted-foreground">{event.actor || "system"}</span>
                        <span className="text-muted-foreground">{event.ts}</span>
                        {event.status && <span className="ml-auto text-xs text-muted-foreground">{event.status}</span>}
                      </summary>
                      <div className="mt-3 grid gap-2 text-xs text-muted-foreground md:grid-cols-2">
                        <div>intent_id：{event.intent_id || "-"}</div>
                        <div>run_id：{event.run_id || "-"}</div>
                        <div>tool_call_id：{event.tool_call_id || "-"}</div>
                        <div>payload_sha256：{shortHash(event.payload_sha256)}</div>
                        <div>prev_hash：{shortHash(event.prev_hash)}</div>
                        <div>event_hash：{shortHash(event.event_hash)}</div>
                      </div>
                      <pre className="mt-3 max-h-64 overflow-auto rounded-md bg-muted p-3 text-xs">{JSON.stringify(event.payload, null, 2)}</pre>
                    </details>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="global">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">全局审计事件</CardTitle>
              <CardDescription>包含 task_id=0 的系统/操作员事件（校验、检查点创建、能力分类等）。</CardDescription>
            </CardHeader>
            <CardContent>
              <div className="mb-3 flex flex-wrap items-center gap-2">
                <Input
                  aria-label="筛选全局审计事件"
                  placeholder="按事件类型 / 工具 / actor / status / task_id 筛选…"
                  value={globalFilter}
                  onChange={(e) => {
                    const next = e.target.value;
                    setGlobalFilter(next);
                    updateFilters(eventFilter, checkpointFilter, eventSince, eventUntil, cpSince, cpUntil, next);
                  }}
                  className="max-w-sm"
                />
                <Input
                  aria-label="全局事件类型精确过滤"
                  placeholder="event_type"
                  value={globalEventType}
                  onChange={(e) => {
                    const next = e.target.value;
                    setGlobalEventType(next);
                    updateGlobalExact(next, globalActor, globalStatus);
                  }}
                  className="w-44"
                />
                <Input
                  aria-label="全局 actor 精确过滤"
                  placeholder="actor"
                  value={globalActor}
                  onChange={(e) => {
                    const next = e.target.value;
                    setGlobalActor(next);
                    updateGlobalExact(globalEventType, next, globalStatus);
                  }}
                  className="w-32"
                />
                <Input
                  aria-label="全局 status 精确过滤"
                  placeholder="status"
                  value={globalStatus}
                  onChange={(e) => {
                    const next = e.target.value;
                    setGlobalStatus(next);
                    updateGlobalExact(globalEventType, globalActor, next);
                  }}
                  className="w-32"
                />
                <Input
                  type="datetime-local"
                  aria-label="全局事件起始时间"
                  value={globalSince}
                  onChange={(e) => {
                    const next = e.target.value;
                    setGlobalSince(next);
                    updateGlobalExact(globalEventType, globalActor, globalStatus, next, globalUntil);
                  }}
                  className="w-52"
                />
                <Input
                  type="datetime-local"
                  aria-label="全局事件结束时间"
                  value={globalUntil}
                  onChange={(e) => {
                    const next = e.target.value;
                    setGlobalUntil(next);
                    updateGlobalExact(globalEventType, globalActor, globalStatus, globalSince, next);
                  }}
                  className="w-52"
                />
                <span className="text-xs text-muted-foreground">已加载 {globalEvents.length} 条</span>
                <Button size="sm" variant="outline" disabled={globalLoading} onClick={() => void loadGlobalEvents(true)}>
                  {globalLoading ? "加载中…" : "刷新全局事件"}
                </Button>
                <Button size="sm" variant="outline" disabled={busy === "export-global-csv"} onClick={() => void exportGlobalEventsCsv()}>
                  {busy === "export-global-csv" ? "导出中…" : "导出全局事件 CSV"}
                </Button>
                {globalHasMore && (
                  <Button size="sm" variant="outline" disabled={globalLoading} onClick={() => void loadGlobalEvents(false)}>
                    加载更多
                  </Button>
                )}
              </div>
              {visibleGlobalEvents.length === 0 ? (
                <div className="py-8 text-center text-sm text-muted-foreground">
                  {globalEvents.length === 0 ? "暂无全局事件" : "没有匹配的全局事件"}
                </div>
              ) : (
                <div className="space-y-2">
                  {visibleGlobalEvents.map((event) => (
                    <details key={event.id} className="rounded-lg border p-3">
                      <summary className="flex cursor-pointer flex-wrap items-center gap-2 text-sm">
                        <span className="font-mono text-xs text-muted-foreground">#{event.id}</span>
                        <Badge variant="outline">{event.event_type}</Badge>
                        {event.tool_name && <Badge variant="secondary">{event.tool_name}</Badge>}
                        <span className="text-muted-foreground">{event.actor || "system"}</span>
                        <span className="text-xs text-muted-foreground">task {event.task_id || "global"}</span>
                        <span className="ml-auto text-xs text-muted-foreground">{event.ts}</span>
                      </summary>
                      <div className="mt-3 grid gap-1 text-xs text-muted-foreground md:grid-cols-2">
                        <div>task_id：{event.task_id}</div>
                        <div>status：{event.status || "-"}</div>
                        <div>event_hash：{shortHash(event.event_hash)}</div>
                        <div>prev_hash：{shortHash(event.prev_hash)}</div>
                      </div>
                      <pre className="mt-3 max-h-64 overflow-auto rounded-md bg-muted p-3 text-xs">{JSON.stringify(event.payload, null, 2)}</pre>
                    </details>
                  ))}
                </div>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="journal">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">工具调用日志</CardTitle>
              <CardDescription>Planner / Worker / MainAgent 的持久化工具调用记录。</CardDescription>
            </CardHeader>
            <CardContent className="overflow-auto">
              {!trace || trace.tool_journal.length === 0 ? (
                <div className="py-8 text-center text-sm text-muted-foreground">暂无工具日志</div>
              ) : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>ID</TableHead>
                      <TableHead>Worker</TableHead>
                      <TableHead>Tool</TableHead>
                      <TableHead>Status</TableHead>
                      <TableHead>Intent</TableHead>
                      <TableHead>Started</TableHead>
                      <TableHead>Output preview</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {trace.tool_journal.map((row) => (
                      <TableRow key={row.id}>
                        <TableCell className="font-mono text-xs">{row.id}</TableCell>
                        <TableCell>{row.worker}</TableCell>
                        <TableCell className="font-mono text-xs">{row.tool_name}</TableCell>
                        <TableCell>
                          <Badge variant={row.is_error ? "destructive" : "outline"}>{row.status}</Badge>
                        </TableCell>
                        <TableCell className="font-mono text-xs">{row.intent_id || "-"}</TableCell>
                        <TableCell className="text-xs">{row.started_at}</TableCell>
                        <TableCell className="max-w-[320px] truncate text-xs text-muted-foreground" title={row.output_preview}>
                          {row.output_preview || "-"}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="checkpoints">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">签名检查点</CardTitle>
              <CardDescription>检查点使用独立审计 HMAC key 签名；创建前会先验证当前全链。</CardDescription>
            </CardHeader>
            <CardContent>
              <div className="mb-3 flex flex-wrap items-center gap-2">
                <Input
                  aria-label="筛选签名检查点"
                  placeholder="按 id / key_id / head_hash / signature 筛选…"
                  value={checkpointFilter}
                  onChange={(e) => {
                    const next = e.target.value;
                    setCheckpointFilter(next);
                    updateFilters(eventFilter, next);
                  }}
                  className="max-w-sm"
                />
                <Input
                  type="datetime-local"
                  aria-label="检查点起始时间"
                  value={cpSince}
                  onChange={(e) => {
                    const next = e.target.value;
                    setCpSince(next);
                    updateFilters(eventFilter, checkpointFilter, eventSince, eventUntil, next, cpUntil);
                  }}
                  className="w-52"
                />
                <Input
                  type="datetime-local"
                  aria-label="检查点结束时间"
                  value={cpUntil}
                  onChange={(e) => {
                    const next = e.target.value;
                    setCpUntil(next);
                    updateFilters(eventFilter, checkpointFilter, eventSince, eventUntil, cpSince, next);
                  }}
                  className="w-52"
                />
                {checkpointFilter && (
                  <span className="text-xs text-muted-foreground">匹配 {visibleCheckpoints.length} / {allCheckpoints.length}</span>
                )}
              </div>
              {!trace || allCheckpoints.length === 0 ? (
                <div className="py-8 text-center text-sm text-muted-foreground">暂无检查点，点击上方“创建签名检查点”。</div>
              ) : visibleCheckpoints.length === 0 ? (
                <div className="py-8 text-center text-sm text-muted-foreground">没有匹配的检查点</div>
              ) : (
                <div className="space-y-2">
                  {visibleCheckpoints.map((cp) => (
                    <div key={cp.id} className="rounded-lg border p-3 text-sm">
                      <div className="flex flex-wrap items-center gap-2">
                        <Badge variant="outline">#{cp.id}</Badge>
                        <span className="font-mono text-xs">{cp.ts}</span>
                        <span className="ml-auto text-xs text-muted-foreground">key {cp.key_id}</span>
                      </div>
                      <div className="mt-2 grid gap-1 text-xs text-muted-foreground md:grid-cols-2">
                        <div>last_event_id：{cp.last_event_id}</div>
                        <div>event_count：{cp.event_count}</div>
                        <div>head_hash：{shortHash(cp.head_hash)}</div>
                        <div>signature：{shortHash(cp.signature)}</div>
                      </div>
                    </div>
                  ))}
                  {hasMoreCheckpoints && (
                    <Button size="sm" variant="outline" disabled={loadingMoreCheckpoints} onClick={() => void loadMoreCheckpoints()}>
                      {loadingMoreCheckpoints ? "加载中…" : "加载更多检查点"}
                    </Button>
                  )}
                </div>
              )}
            </CardContent>
          </Card>
        </TabsContent>

        <TabsContent value="policy">
          <div className="grid gap-4 lg:grid-cols-2">
            <Card>
              <CardHeader>
                <CardTitle className="text-base">模式策略</CardTitle>
                <CardDescription>常规任务与无限制任务的能力域边界。</CardDescription>
              </CardHeader>
              <CardContent className="space-y-3">
                {(policy?.modes ?? []).map((mode) => (
                  <div key={String(mode.mode)} className="rounded-lg border p-3 text-sm">
                    <div className="flex items-center gap-2">
                      <Badge variant={mode.mode === "shell" ? "destructive" : "default"}>{String(mode.display_mode ?? mode.mode)}</Badge>
                      <span>{String(mode.label ?? mode.mode)}</span>
                    </div>
                    <div className="mt-2 grid grid-cols-2 gap-1 text-xs text-muted-foreground">
                      <div>内网内容：{String(mode.intranet_content)}</div>
                      <div>持久化会话：{String(mode.persistent_session)}</div>
                      <div>隧道/横向/域：{String(mode.tunnel_lateral_domain)}</div>
                      <div>外部 Web 攻击：{String(mode.external_web_attack)}</div>
                    </div>
                    <p className="mt-2 text-xs text-muted-foreground">{String(mode.description ?? "")}</p>
                  </div>
                ))}
                {trace?.policy_snapshot && (
                  <div className="rounded-lg border border-dashed p-3 text-xs text-muted-foreground">
                    任务固定策略快照：v{trace.policy_snapshot.policy_version} · mode {trace.policy_snapshot.mode} · 内网 {String(trace.policy_snapshot.intranet_content)}
                  </div>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardHeader>
                <CardTitle className="text-base">工具能力分类</CardTitle>
                <CardDescription>为 MCP / 自定义工具指定 required_mode；常规任务不会收到不匹配或内网命名空间的工具。</CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <div className="grid gap-2 md:grid-cols-2">
                  <div className="space-y-1">
                    <Label htmlFor="cap-key">tool_key</Label>
                    <Input id="cap-key" placeholder="mcp__server__tool" value={capKey} onChange={(e) => setCapKey(e.target.value)} />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="cap-domain">domain</Label>
                    <Input id="cap-domain" value={capDomain} onChange={(e) => setCapDomain(e.target.value)} />
                  </div>
                  <div className="space-y-1">
                    <Label>required_mode</Label>
                    <Select value={capMode} onValueChange={setCapMode}>
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="any">any</SelectItem>
                        <SelectItem value="pentest">pentest（常规）</SelectItem>
                        <SelectItem value="shell">shell（无限制）</SelectItem>
                        <SelectItem value="disabled">disabled（禁用）</SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="cap-note">note</Label>
                    <Input id="cap-note" value={capNote} onChange={(e) => setCapNote(e.target.value)} />
                  </div>
                </div>
                <Button size="sm" disabled={busy === "save-capability"} onClick={() => void saveCapability()}>
                  {busy === "save-capability" ? "保存中…" : "保存工具能力分类"}
                </Button>
                <div className="max-h-72 overflow-auto rounded-lg border">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>tool_key</TableHead>
                        <TableHead>domain</TableHead>
                        <TableHead>required_mode</TableHead>
                        <TableHead>note</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {capabilities.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={4} className="py-6 text-center text-sm text-muted-foreground">暂无显式分类</TableCell>
                        </TableRow>
                      ) : (
                        capabilities.map((cap) => (
                          <TableRow key={cap.tool_key}>
                            <TableCell className="font-mono text-xs">{cap.tool_key}</TableCell>
                            <TableCell className="text-xs">{cap.domain}</TableCell>
                            <TableCell><Badge variant={cap.required_mode === "shell" ? "destructive" : "outline"}>{cap.required_mode}</Badge></TableCell>
                            <TableCell className="max-w-[220px] truncate text-xs text-muted-foreground">{cap.note || "-"}</TableCell>
                          </TableRow>
                        ))
                      )}
                    </TableBody>
                  </Table>
                </div>
                {standardTools.length > 0 && (
                  <div className="space-y-2">
                    <div className="text-xs font-medium text-muted-foreground">已注册标准外部攻击工具（{standardTools.length}）</div>
                    <div className="grid gap-2 md:grid-cols-2">
                      {standardTools.map((tool) => (
                        <div key={tool.name} className="rounded-lg border p-2 text-xs">
                          <div className="flex items-center gap-2">
                            <span className="font-mono">{tool.name}</span>
                            {tool.category && <Badge variant="secondary">{tool.category}</Badge>}
                            {tool.risk_level && <Badge variant={tool.risk_level === "high" ? "destructive" : "outline"}>{tool.risk_level}</Badge>}
                            {tool.effective_enabled === false && <Badge variant="destructive">已禁用</Badge>}
                            <Badge variant="outline" className="ml-auto">{tool.required_mode}</Badge>
                          </div>
                          <p className="mt-1 text-muted-foreground">{tool.description}</p>
                        </div>
                      ))}
                    </div>
                  </div>
                )}
              </CardContent>
            </Card>
          </div>
        </TabsContent>
      </Tabs>
    </div>
  );
}
