import { useEffect, useMemo, useRef } from "react"

import {
  fromSnapshot,
  progressWords,
  type LiveReply,
  type LiveSnapshot,
} from "@/domain/live-reply"
import { dataOf, useData } from "@/lib/api"
import type { ConversationData, TurnView } from "@/pages/conversation/types"
import { useRefreshConversation } from "@/pages/conversation/use-refresh-conversation"
import { useAppSelector } from "@/store"

// What the replies being written are doing. While the conversation's live channel is followed the server tells it as it
// changes; while it is not, because the live layer is off or the socket is down, the page asks for it every second or two.

// pollRunning and pollProgress are how often a page asks when it is not told: the reply of a conversation with one agent,
// drawn whole, and the one line of each running reply of a room.
const pollRunning = 1_500
const pollProgress = 2_000

type Progress = Pick<LiveReply, "what" | "detail" | "steps">

const none: Record<string, LiveReply> = {}

function useFollowing(room: string): boolean {
  return useAppSelector((all) => all.rooms[room]?.following ?? false)
}

function useReplies(room: string): Record<string, LiveReply> {
  return useAppSelector((all) => all.rooms[room]?.replies ?? none)
}

// useRunningReply is the reply a conversation with one agent is writing: as the live channel told it, or as the server gave it
// when asked, until the live channel has told the whole of it.
export function useRunningReply(page: ConversationData): LiveReply | undefined {
  const room = page.Instance.ID
  const following = useFollowing(room)
  const told = useReplies(room)[page.Latest]
  const whole = following && Boolean(told?.items)
  const asked = dataOf(
    useData<LiveSnapshot>(`${page.Path}/live`, {
      pollingInterval: following ? 0 : pollRunning,
      skip: whole,
    })
  )
  const thread = page.Thread.ID
  const latest = page.Latest
  const given = useMemo(
    () =>
      asked && asked.turn === latest ? fromSnapshot(thread, asked) : undefined,
    [asked, latest, thread]
  )
  const refresh = useRefreshConversation(page.Path)
  const moved = asked !== undefined && asked.turn !== latest
  useEffect(() => {
    if (moved) refresh({ turns: false })
  }, [moved, asked?.turn, refresh])
  return whole ? told : (given ?? told)
}

// useHolding is what the conversation's current turn waits for: what the live channel says once it has told the reply, since a
// turn that waited when the page was drawn may have started since, and what the page said before that.
export function useHolding(page: ConversationData): string {
  const reply = useRunningReply(page)
  return reply ? reply.holding : page.Holding
}

// useRoomProgress is the line of each reply a room's agents are writing in this conversation, by turn.
export function useRoomProgress(
  page: ConversationData,
  running: boolean
): Record<string, string> {
  const room = page.Instance.ID
  const following = useFollowing(room)
  const replies = useReplies(room)
  const asked = dataOf(
    useData<Record<string, Progress>>(`${page.Path}/progress`, {
      pollingInterval: pollProgress,
      skip: !running || following,
    })
  )
  const thread = page.Thread.ID
  return useMemo(() => {
    if (!following) return wordsByTurn(asked ?? {})
    const here = Object.entries(replies).filter(
      ([, reply]) => reply.thread === thread
    )
    return wordsByTurn(Object.fromEntries(here))
  }, [following, replies, asked, thread])
}

function wordsByTurn(
  progress: Record<string, Progress>
): Record<string, string> {
  return Object.fromEntries(
    Object.entries(progress).map(([turn, each]) => [turn, progressWords(each)])
  )
}

// useReplyEnded reads the page and the side list again once the reply a conversation was waiting on shows as finished among its
// turns, however the turns learnt it: from the live channel's word that it ended, or from asking whether anything changed.
export function useReplyEnded(page: ConversationData, turns: TurnView[]) {
  const refresh = useRefreshConversation(page.Path)
  const ended = page.Waiting && finished(turns, page.Latest)
  const told = useRef("")
  useEffect(() => {
    if (!ended || told.current === page.Latest) return
    told.current = page.Latest
    refresh({ turns: false })
  }, [ended, page.Latest, refresh])
}

function finished(turns: TurnView[], id: string): boolean {
  return turns.some((turn) => turn.ID === id && turn.Done)
}
