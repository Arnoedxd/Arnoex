import type { LogLine } from "@/lib/types";

// History uses negative synthetic keys. Deduplicate persisted rows by db_id
// when available (history replay and live SSE can carry the same DB row under
// different seq), and otherwise by the current visible stream sequence. When
// the live tail is full, dropped seq values may be reused; db_id rows with the
// same seq remain distinct. Only rotate the positive SSE suffix.
export function appendLive(prev: LogLine[], batch: LogLine[]): LogLine[] {
  if (!batch.length) return prev;

  let split = 0;
  if (prev.length && prev[0].seq < 0) {
    split = 1;
    while (split < prev.length && prev[split].seq <= 0) split++;
  }
  const history = prev.slice(0, split);
  const live = prev.slice(split);

  const dbCounts = new Map<number, number>();
  const seqCounts = new Map<number, number>();
  const adjust = (line: LogLine, delta: number) => {
    if (line.db_id && line.db_id > 0) {
      const next = (dbCounts.get(line.db_id) ?? 0) + delta;
      if (next > 0) dbCounts.set(line.db_id, next);
      else dbCounts.delete(line.db_id);
    } else {
      const next = (seqCounts.get(line.seq) ?? 0) + delta;
      if (next > 0) seqCounts.set(line.seq, next);
      else seqCounts.delete(line.seq);
    }
  };
  for (const line of prev) adjust(line, 1);

  let liveStart = 0;
  let accepted = 0;
  for (const line of batch) {
    const hasDb = Boolean(line.db_id && line.db_id > 0);
    if (hasDb ? (dbCounts.get(line.db_id as number) ?? 0) > 0 : (seqCounts.get(line.seq) ?? 0) > 0) {
      continue;
    }
    live.push(line);
    adjust(line, 1);
    accepted++;
    while (live.length - liveStart > 3000) {
      adjust(live[liveStart], -1);
      liveStart++;
    }
  }
  if (!accepted) return prev;

  const tail = live.slice(liveStart);
  return history.length ? history.concat(tail) : tail;
}
