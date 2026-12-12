import { dataOf, useData } from "@/lib/api"
import type { ConversationData } from "@/pages/conversation/types"

export interface LiveItem {
  kind: "said" | "step"
  text?: string
  what?: string
  detail?: string
  failed?: boolean
  worked?: boolean
}

// LiveTurn is /live: what the conversation's current turn has done so far.
export interface LiveTurn {
  // turn is the turn the live state is of; another than the page's means the page is out of date.
  turn: string
  items: LiveItem[] | null
  steps: number
  cut?: boolean
  // holding is what a turn that has not started waits for.
  holding?: string
}

// useLiveTurn follows the conversation's current turn while a reply is being written. Every part of the page that asks shares
// the one request.
export function useLiveTurn(page: ConversationData): LiveTurn | undefined {
  return dataOf(
    useData<LiveTurn>(`${page.Path}/live`, { pollingInterval: 1_500 })
  )
}

// holdingNow is what the page's current turn waits for, as the live state says once it comes, since a turn that waited when
// the page was drawn may have started since.
export function holdingNow(
  page: ConversationData,
  live: LiveTurn | undefined
): string {
  if (live && live.turn === page.Latest) return live.holding ?? ""
  return page.Holding
}
