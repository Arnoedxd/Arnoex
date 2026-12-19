"use client";

import * as React from "react";

import { Link } from "react-router-dom";
import { LightbulbIcon, SaveIcon, SparklesIcon } from "lucide-react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { AdvisorConfig, AdvisorTestResult, LLMProfile } from "@/lib/types";
import { cn } from "@/lib/utils";

const DEFAULT_CONFIG: AdvisorConfig = {
  enabled: false,
  profile_id: 0,
  general_profile_id: 0,
  defensive_profile_id: 0,
  template: "general",
  custom_prompt: "",
  temperature: 0.2,
  max_tokens: 1024,
  timeout_seconds: 45,
  templates: [],
};

function effectiveAdvisorProfileId(cfg: AdvisorConfig): number {
  if (cfg.template === "general" && (cfg.general_profile_id ?? 0) > 0) return cfg.general_profile_id ?? 0;
  if (cfg.template === "defensive" && (cfg.defensive_profile_id ?? 0) > 0) return cfg.defensive_profile_id ?? 0;
  return cfg.profile_id;
}

export default function AdvisorPage() {
  const [config, setConfig] = React.useState<AdvisorConfig | null>(null);
  const [profiles, setProfiles] = React.useState<LLMProfile[]>([]);
  const [loading, setLoading] = React.useState(true);
  const [saving, setSaving] = React.useState(false);
  const [testing, setTesting] = React.useState(false);
  const [testResult, setTestResult] = React.useState<AdvisorTestResult | null>(null);

  React.useEffect(() => {
    Promise.all([api.advisorConfig(), api.llmProfiles()])
      .then(([cfg, list]) => {
        setConfig({ ...DEFAULT_CONFIG, ...cfg, templates: cfg.templates ?? [] });
        setProfiles(list);
      })
      .catch((e) => toast.error("加载顾问配置失败：" + (e as Error).message))
      .finally(() => setLoading(false));
  }, []);

  const update = (patch: Partial<AdvisorConfig>) => {
    setConfig((prev) => (prev ? { ...prev, ...patch } : prev));
    setTestResult(null);
  };

  const save = async () => {
    if (!config) return;
    if (config.enabled && !effectiveAdvisorProfileId(config)) {
      toast.error("启用顾问前，请先选择一个独立模型配置");
      return;
    }
    setSaving(true);
    try {
      const saved = await api.saveAdvisorConfig(config);
      setConfig({ ...DEFAULT_CONFIG, ...saved, templates: saved.templates ?? config.templates ?? [] });
      toast.success("顾问配置已保存");
    } catch (e) {
      toast.error("保存失败：" + (e as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const test = async () => {
    setTesting(true);
    setTestResult(null);
    try {
      const result = await api.testAdvisor();
      setTestResult(result);
      if (result.ok) toast.success(`顾问连接正常（${result.elapsed_ms}ms）`);
      else toast.error(result.error || "顾问连接失败");
    } catch (e) {
      const message = (e as Error).message;
      setTestResult({ ok: false, elapsed_ms: 0, error: message });
      toast.error("顾问连接失败：" + message);
    } finally {
      setTesting(false);
    }
  };

  if (loading || !config) {
    return <div className="p-6 text-sm text-muted-foreground">正在加载顾问配置…</div>;
  }

  const templates = config.templates ?? [];
  const selectedTemplate = templates.find((t) => t.id === config.template) ?? templates[0];

  return (
    <div className="space-y-6 p-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="flex items-center gap-2 text-xl font-semibold tracking-tight">
            <LightbulbIcon className="size-5" />
            顾问
          </h1>
          <p className="mt-1 text-sm text-muted-foreground">
            独立顾问模型：在任务执行中由 planner / worker 通过 ask_advisor 咨询态势研判建议；不参与任务故障转移链，也不能执行工具或修改任务。
          </p>
        </div>
        <Badge variant="outline" className="shrink-0">
          独立模型配置
        </Badge>
      </div>

      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_360px]">
        <div className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="text-base">启用与模型</CardTitle>
              <CardDescription>顾问模型可以单独设置，不会改变任务/全局/各 Agent 的模型绑定。</CardDescription>
            </CardHeader>
            <CardContent className="space-y-5">
              <div className="flex items-center justify-between gap-4 rounded-lg border p-4">
                <div>
                  <Label htmlFor="advisor-enabled" className="text-sm font-medium">启用顾问模型</Label>
                  <p className="mt-1 text-xs text-muted-foreground">关闭后 ask_advisor 不显示给 planner/worker，测试接口返回未启用。</p>
                </div>
                <Switch id="advisor-enabled" checked={config.enabled} onCheckedChange={(v) => update({ enabled: v })} />
              </div>

              <div className="grid gap-2">
                <Label htmlFor="advisor-profile">独立 LLM 配置</Label>
                <Select
                  value={String(config.profile_id || 0)}
                  onValueChange={(v) => update({ profile_id: Number(v) || 0 })}
                >
                  <SelectTrigger id="advisor-profile" className="w-full max-w-xl">
                    <SelectValue placeholder="选择一个独立模型配置" />
                  </SelectTrigger>
                  <SelectContent position="popper">
                    <SelectItem value="0">未绑定</SelectItem>
                    {profiles.map((p) => (
                      <SelectItem key={p.id} value={String(p.id)}>
                        {p.name} · {p.model}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
                <p className="text-xs text-muted-foreground">
                  建议在 <Link className="text-primary underline" to="/system/llm">系统 → LLM</Link> 新建一个专用于顾问的配置（例如「顾问-通用」或「顾问-防御」），再在这里选择；顾问调用不会回退到任务模型。
                </p>
              </div>

              <div className="grid gap-3 rounded-lg border bg-muted/20 p-4 sm:grid-cols-2">
                <div className="sm:col-span-2">
                  <div className="text-sm font-medium">模板专用模型配置（可选）</div>
                  <p className="mt-1 text-xs text-muted-foreground">
                    通用模板可绑定不受安全拦截的模型（如 go3）；防御性模板可绑定 GPT-6.3。留空则跟随上面的默认独立配置。
                  </p>
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="advisor-general-profile">通用模板模型</Label>
                  <Select
                    value={String(config.general_profile_id ?? 0)}
                    onValueChange={(v) => update({ general_profile_id: Number(v) || 0 })}
                  >
                    <SelectTrigger id="advisor-general-profile" className="w-full">
                      <SelectValue placeholder="跟随默认配置" />
                    </SelectTrigger>
                    <SelectContent position="popper">
                      <SelectItem value="0">跟随默认配置</SelectItem>
                      {profiles.map((p) => (
                        <SelectItem key={`general-${p.id}`} value={String(p.id)}>
                          {p.name} · {p.model}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="advisor-defensive-profile">防御性模板模型</Label>
                  <Select
                    value={String(config.defensive_profile_id ?? 0)}
                    onValueChange={(v) => update({ defensive_profile_id: Number(v) || 0 })}
                  >
                    <SelectTrigger id="advisor-defensive-profile" className="w-full">
                      <SelectValue placeholder="跟随默认配置" />
                    </SelectTrigger>
                    <SelectContent position="popper">
                      <SelectItem value="0">跟随默认配置</SelectItem>
                      {profiles.map((p) => (
                        <SelectItem key={`defensive-${p.id}`} value={String(p.id)}>
                          {p.name} · {p.model}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                </div>
              </div>

              <div className="grid gap-2">
                <Label>顾问模板</Label>
                <p className="text-xs text-muted-foreground">
                  通用模板：可直接询问网安内容；防御性模板：适用于类似 GPT、对网安内容有安全限制的模型，系统会先按态势研判组织成防御性问法再发送。
                </p>
                <div className="grid gap-3 md:grid-cols-2">
                  {templates.map((t) => {
                    const active = config.template === t.id;
                    return (
                      <button
                        key={t.id}
                        type="button"
                        onClick={() => update({ template: t.id })}
                        className={cn(
                          "rounded-lg border p-4 text-left transition-colors",
                          active ? "border-primary bg-primary/5 ring-1 ring-primary" : "hover:bg-accent/50",
                        )}
                      >
                        <div className="flex items-center justify-between gap-2">
                          <span className="font-medium">{t.name}</span>
                          {active && <Badge variant="secondary" className="text-[10px]">当前</Badge>}
                        </div>
                        <p className="mt-2 text-xs leading-relaxed text-muted-foreground">{t.description}</p>
                        <code className="mt-3 inline-block rounded bg-muted px-1.5 py-0.5 text-[11px] text-muted-foreground">
                          {t.id}
                        </code>
                      </button>
                    );
                  })}
                </div>
              </div>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">推理与提示词</CardTitle>
              <CardDescription>数值只作用于顾问单次请求，不改变任务级预算。</CardDescription>
            </CardHeader>
            <CardContent className="space-y-5">
              <div className="grid gap-4 sm:grid-cols-3">
                <div className="grid gap-2">
                  <Label htmlFor="advisor-temperature">Temperature</Label>
                  <Input
                    id="advisor-temperature"
                    type="number"
                    step="0.1"
                    min={0}
                    max={2}
                    value={config.temperature}
                    onChange={(e) => update({ temperature: Number(e.target.value) })}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="advisor-max-tokens">最大输出 token</Label>
                  <Input
                    id="advisor-max-tokens"
                    type="number"
                    min={128}
                    max={8192}
                    value={config.max_tokens}
                    onChange={(e) => update({ max_tokens: Number(e.target.value) })}
                  />
                </div>
                <div className="grid gap-2">
                  <Label htmlFor="advisor-timeout">单次超时（秒）</Label>
                  <Input
                    id="advisor-timeout"
                    type="number"
                    min={5}
                    max={120}
                    value={config.timeout_seconds}
                    onChange={(e) => update({ timeout_seconds: Number(e.target.value) })}
                  />
                </div>
              </div>

              <div className="grid gap-2">
                <Label htmlFor="advisor-custom-prompt">额外关注点（可选）</Label>
                <Textarea
                  id="advisor-custom-prompt"
                  rows={4}
                  placeholder="例如：优先关注有真实回显证据的漏洞，忽略纯指纹推测。"
                  value={config.custom_prompt}
                  onChange={(e) => update({ custom_prompt: e.target.value })}
                />
                <p className="text-xs text-muted-foreground">追加在模板提示词之后，作为偏好；不能覆盖模板中的只读、无工具、不得修改任务等约束。</p>
              </div>
            </CardContent>
          </Card>
        </div>

        <div className="space-y-6">
          <Card>
            <CardHeader>
              <CardTitle className="flex items-center gap-2 text-base"><SparklesIcon className="size-4" />当前模板预览</CardTitle>
              <CardDescription>{selectedTemplate?.description || "选择模板后查看提示词"}</CardDescription>
            </CardHeader>
            <CardContent>
              <pre className="max-h-80 overflow-auto whitespace-pre-wrap break-words rounded-md bg-muted p-3 font-mono text-[11px] leading-relaxed text-muted-foreground">
                {selectedTemplate?.prompt || "暂无模板"}
                {config.custom_prompt.trim() ? `\n\n【额外关注点】\n${config.custom_prompt}` : ""}
              </pre>
            </CardContent>
          </Card>

          <Card>
            <CardHeader>
              <CardTitle className="text-base">连接测试</CardTitle>
              <CardDescription>使用当前已保存的配置发送一条固定测试消息，不使用任务或自定义 prompt。</CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="flex gap-2">
                <Button type="button" variant="outline" onClick={() => void test()} disabled={testing}>
                  {testing ? "测试中…" : "测试顾问连接"}
                </Button>
                <Button type="button" onClick={() => void save()} disabled={saving}>
                  <SaveIcon data-icon="inline-start" />
                  {saving ? "保存中…" : "保存配置"}
                </Button>
              </div>
              {testResult && (
                <div className={cn(
                  "rounded-md border p-3 text-xs leading-relaxed",
                  testResult.ok ? "border-emerald-500/40 bg-emerald-500/5" : "border-destructive/40 bg-destructive/5",
                )}>
                  {testResult.ok ? (
                    <>
                      <div className="font-medium">连接正常 · {testResult.elapsed_ms}ms</div>
                      <div className="mt-1 whitespace-pre-wrap text-muted-foreground">{testResult.reply}</div>
                    </>
                  ) : (
                    <div className="text-destructive">{testResult.error || "连接失败"}</div>
                  )}
                </div>
              )}
              <p className="text-xs text-muted-foreground">
                测试接口使用已保存配置；修改配置后请先保存再测试。
              </p>
            </CardContent>
          </Card>
        </div>
      </div>
    </div>
  );
}
