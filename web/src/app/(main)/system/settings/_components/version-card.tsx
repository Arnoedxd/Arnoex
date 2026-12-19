import * as React from "react";

import { CpuIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";

/** Local fork version information. Upstream ARTEX auto-update is intentionally disabled. */
export function VersionCard() {
  const [version, setVersion] = React.useState("…");

  React.useEffect(() => {
    fetch("/api/health", { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((v: { version?: string } | null) => {
        if (v?.version) setVersion(v.version);
      })
      .catch(() => {});
  }, []);

  return (
    <Card className="mb-4 break-inside-avoid md:mb-6">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <CpuIcon className="size-4" />
          版本信息
        </CardTitle>
        <CardDescription>
          ARNOEX 本地二开版本；内置自动检查、下载和安装更新已禁用，升级请使用经过确认的 ARNOEX 本地安装包。
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap items-center gap-2 text-sm">
        <span className="text-muted-foreground">当前版本</span>
        <Badge variant="secondary" className="font-mono">{version}</Badge>
        <Badge variant="outline">本地二开</Badge>
        <span className="text-xs text-muted-foreground">升级由本地维护人员手动完成</span>
      </CardContent>
    </Card>
  );
}
