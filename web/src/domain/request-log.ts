import type { RequestOutcome, RequestRow } from "@/lib/types"

const outcomeWords: Record<RequestOutcome, string> = {
  ok: "OK",
  failed: "Failed",
  refused: "Refused",
}

// outcomeOf is how a call ended, as its badge names it.
export function outcomeOf(row: RequestRow): string {
  return outcomeWords[row.Outcome]
}

// statusOf is the provider's status as a cell shows it. A call that got no answer has none.
export function statusOf(row: RequestRow): string {
  return row.Status ? String(row.Status) : "no answer"
}

// tokensOf is what went in and came out, with the part of what went in that the provider's cache answered.
export function tokensOf(row: RequestRow): string {
  const cached =
    row.Cached !== "—" && row.Cached !== "0" ? ` (${row.Cached} cached)` : ""
  return `${row.In} in${cached}, ${row.Out} out`
}

// followsLive says whether new calls belong on the page shown: only the first page holds the newest calls, so a later page
// stays as it is while calls come in.
export function followsLive(search: string): boolean {
  return !new URLSearchParams(search).get("after")
}
