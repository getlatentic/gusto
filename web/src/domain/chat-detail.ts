// How much of an agent's work a conversation shows, chosen per person. Only what is drawn changes; the record keeps all of it.

export type ChatDetail = "all" | "failed" | "none" | "zen"

export const chatDetails: { value: ChatDetail; label: string; hint: string }[] =
  [
    { value: "all", label: "Every step", hint: "Everything the agent did" },
    {
      value: "failed",
      label: "Failed steps",
      hint: "A step shows while it runs, and stays unless the agent said it worked",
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
  worked?: boolean
}

// liveItemsShown is what of a running reply is drawn: its words, and the steps the detail keeps. Failed steps keeps every step
// the agent has not said worked: one still running, one that failed, and one from an agent that never says.
export function liveItemsShown<T extends Item>(
  items: T[],
  detail: ChatDetail
): T[] {
  if (detail === "zen") return []
  if (detail === "all") return items
  return items.filter(
    (item) => item.kind === "said" || (detail === "failed" && !item.worked)
  )
}

// finishedStepsShown is which steps of a finished reply are listed, as liveItemsShown keeps them.
export function finishedStepsShown<T extends { Worked?: boolean }>(
  steps: T[],
  detail: ChatDetail
): T[] {
  if (detail === "all") return steps
  if (detail === "failed") return steps.filter((step) => !step.Worked)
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
