import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";

export type FindingSource = "ARNOEX" | "CYB";

export function normalizeFindingSource(source?: string): FindingSource {
  return (source || "").trim().toUpperCase() === "CYB" ? "CYB" : "ARNOEX";
}

export function findingSourceLabel(source?: string): string {
  const s = normalizeFindingSource(source);
  return s === "CYB" ? "CYB 同步" : "Arnoex 原生";
}

/** Source badge shown in finding lists, task tabs and detail headers. */
export function FindingSourceBadge({ source, className }: { source?: string; className?: string }) {
  const normalized = normalizeFindingSource(source);
  return (
    <Badge
      variant="outline"
      title={normalized === "CYB" ? "来源：CYB 同步" : "来源：Arnoex 原生"}
      className={cn(
        "shrink-0 px-1.5 font-mono text-[10px] font-semibold tracking-tight",
        normalized === "CYB"
          ? "border-sky-500/50 bg-sky-500/10 text-sky-700 dark:text-sky-300"
          : "border-emerald-500/50 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300",
        className,
      )}
    >
      {normalized}
    </Badge>
  );
}

/** Stable public number, falling back to the internal finding id for legacy rows. */
export function FindingPublicId({
  publicId,
  findingId,
  id,
  className,
}: {
  publicId?: string;
  findingId?: string;
  id?: string;
  className?: string;
}) {
  const text = publicId?.trim() || (findingId ? `FINDING-${findingId}` : id ? `NODE-${id}` : "未编号");
  return (
    <code
      className={cn(
        "shrink-0 rounded bg-muted px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground",
        className,
      )}
      title="漏洞公开编号（AI 复查/报告引用使用）"
    >
      {text}
    </code>
  );
}
