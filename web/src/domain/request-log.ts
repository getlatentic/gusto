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

// steppedFrom is the call a step away from the one open, newer for -1 and older for 1, or none past either end of the page.
export function steppedFrom(
  rows: RequestRow[],
  id: string,
  by: -1 | 1
): RequestRow | undefined {
  const at = rows.findIndex((row) => row.ID === id)
  return at < 0 ? undefined : rows[at + by]
}

// stepOf is the step a key in the open call asks for: j or the down arrow for the older call, k or the up arrow for the newer.
export function stepOf(key: string): -1 | 1 | undefined {
  if (key === "j" || key === "ArrowDown") return 1
  if (key === "k" || key === "ArrowUp") return -1
  return undefined
}

// callInHash is the call the address's hash names, which is how a link opens one call. A hash cut short or mistyped names none.
export function callInHash(hash: string): string {
  try {
    return decodeURIComponent(hash.replace(/^#/, ""))
  } catch {
    return ""
  }
}

// callPath is where the drawer reads one call and the calls around it.
export function callPath(id: string): string {
  return "/app/api/admin/requests/" + encodeURIComponent(id)
}
