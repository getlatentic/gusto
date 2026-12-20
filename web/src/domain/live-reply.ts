// A reply still being written, as the server tells it over the conversation's live channel or gives it when asked: the step it
// is on and, for a conversation with one agent, everything it has said and done so far. Nothing here draws or connects.

// LiveItem is one thing a reply did, in the order it happened: words it said, or a step it took.
export interface LiveItem {
  kind: "said" | "step"
  text?: string
  what?: string
  detail?: string
  failed?: boolean
  worked?: boolean
}

// TimelineChange is the end of a reply's list from the first item that changed: the first `from` items stay, `items` follow them,
// and the list then holds `count`. Two lists with the same `skip` begin at the same place in what the reply said.
export interface TimelineChange {
  from: number
  items: LiveItem[]
  count: number
  skip: number
  cut?: boolean
}

// ReplyFrame is one reply's news on a conversation's live channel.
export interface ReplyFrame {
  v: number
  type: "reply"
  room: string
  thread: string
  turn: string
  done?: boolean
  holding?: string
  what?: string
  detail?: string
  steps: number
  timeline?: TimelineChange
}

// LiveSnapshot is what /instances/{id}/threads/{thread}/live answers: the latest reply of a conversation as it is now.
export interface LiveSnapshot {
  turn: string
  items: LiveItem[] | null
  steps: number
  cut?: boolean
  skip: number
  holding?: string
}

// LiveReply is a reply as the page knows it. items is null when the page has not been told its list, or missed part of it.
export interface LiveReply {
  thread: string
  turn: string
  holding: string
  what: string
  detail: string
  steps: number
  items: LiveItem[] | null
  skip: number
  cut: boolean
}

// carried is the list a change leaves, or null when the change carries on from a list the page does not have.
export function carried(
  before: LiveReply | undefined,
  change: TimelineChange
): LiveItem[] | null {
  if (change.from === 0) return change.items
  const kept = before?.items
  if (!kept || before.skip !== change.skip || kept.length < change.from)
    return null
  const items = [...kept.slice(0, change.from), ...change.items]
  return items.length === change.count ? items : null
}

// applyReply is a reply after a frame. A frame for a room carries no list, and leaves the one there is.
export function applyReply(
  before: LiveReply | undefined,
  frame: ReplyFrame
): LiveReply {
  const change = frame.timeline
  return {
    thread: frame.thread,
    turn: frame.turn,
    holding: frame.holding ?? "",
    what: frame.what ?? "",
    detail: frame.detail ?? "",
    steps: frame.steps,
    items: change ? carried(before, change) : (before?.items ?? null),
    skip: change?.skip ?? before?.skip ?? 0,
    cut: change ? Boolean(change.cut) : (before?.cut ?? false),
  }
}

// lastStep is the last step in a list.
function lastStep(items: LiveItem[]): LiveItem | undefined {
  return items.findLast((item) => item.kind === "step")
}

// fromSnapshot is a reply as the server gave it when asked.
export function fromSnapshot(thread: string, live: LiveSnapshot): LiveReply {
  const items = live.items ?? []
  const latest = lastStep(items)
  return {
    thread,
    turn: live.turn,
    holding: live.holding ?? "",
    what: latest?.what ?? "",
    detail: latest?.detail ?? "",
    steps: live.steps,
    items,
    skip: live.skip ?? 0,
    cut: Boolean(live.cut),
  }
}

// progressWords is what a running reply is doing, as its line says it: the step it is on, and what it is acting on.
export function progressWords(
  reply: Pick<LiveReply, "what" | "detail" | "steps"> | undefined
): string {
  if (!reply?.what) return ""
  const step = reply.steps ? `${reply.what} · step ${reply.steps}` : reply.what
  return reply.detail ? `${step} ${reply.detail}` : step
}

// elapsed is how long something has been going, as a clock reads it.
export function elapsed(seconds: number): string {
  const minutes = Math.floor(seconds / 60)
  return minutes
    ? `${minutes}m ${String(seconds % 60).padStart(2, "0")}s`
    : `${seconds}s`
}
