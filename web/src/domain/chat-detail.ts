// How much of an agent's work a conversation shows, chosen per device. Only what is drawn changes; the record keeps all of it.

export type ChatDetail = "all" | "failed" | "none" | "zen"

export const chatDetails: { value: ChatDetail; label: string; hint: string }[] =
  [
    { value: "all", label: "Every step", hint: "Everything the agent did" },
    {
      value: "failed",
      label: "Failed steps",
      hint: "A step shows while it runs, and stays only if it failed",
    },
    { value: "none", label: "No steps", hint: "The agent's words only" },
    {
      value: "zen",
      label: "Answer only",
      hint: "Your message and the agent's final answer",
    },
  ]

export function isChatDetail(value: unknown): value is ChatDetail {
  return chatDetails.some((detail) => detail.value === value)
}

interface Item {
  kind: "said" | "step"
  failed?: boolean
}

// liveItemsShown is what of a running reply is drawn: its words, and the steps the detail keeps. The newest step is the one
// running, so it shows until it ends.
export function liveItemsShown<T extends Item>(
  items: T[],
  detail: ChatDetail
): T[] {
  if (detail === "zen") return []
  if (detail === "all") return items
  const newest = items.findLastIndex((item) => item.kind === "step")
  return items.filter(
    (item, index) =>
      item.kind === "said" ||
      (detail === "failed" && (item.failed || index === newest))
  )
}

// finishedStepsShown is which steps of a finished reply are listed.
export function finishedStepsShown<T extends { Failed?: boolean }>(
  steps: T[],
  detail: ChatDetail
): T[] {
  if (detail === "all") return steps
  if (detail === "failed") return steps.filter((step) => step.Failed)
  return []
}

// doingWords is the line a running reply leads with: what it waits for, else the step it is on when steps are shown.
export function doingWords(
  detail: ChatDetail,
  holding: string | undefined,
  newestStep: string | undefined
): string {
  if (holding) return holding
  if (detail === "all" || detail === "failed") return newestStep || "Working"
  return "Working"
}

// replyShown is the HTML a finished reply is drawn with: in Zen its last words alone, when the server could tell them apart.
export function replyShown(
  turn: { ReplyHTML: string; FinalHTML?: string },
  detail: ChatDetail
): string {
  return detail === "zen" && turn.FinalHTML ? turn.FinalHTML : turn.ReplyHTML
}
