import { useEffect, useState } from "react"

import type { Present } from "@/lib/room-socket"
import type { ConversationData, TurnsData } from "@/pages/conversation/types"
import { useAppSelector } from "@/store"
import { roomApi, sayInRoom, stopInRoom, typedInRoom } from "@/store/room-live"

export interface RoomLive {
  turns: TurnsData
  // online says the room's stream is up, so a message of words alone goes over it.
  online: boolean
  here: Present[]
  say: (text: string) => Promise<void>
  // stop asks a reply to stop over the socket, and says whether it did; the page sends the stop form when it did not.
  stop: (ref: string) => Promise<boolean>
  typed: () => void
}

const nobody: Record<string, { name: string; until: number }> = {}
const noone: Present[] = []

// useRoomLive is a conversation as it is now. Reading its turns opens its live connection (see store/room-live.ts), which keeps
// them current and is closed when no page reads them.
export function useRoomLive(page: ConversationData): RoomLive {
  const room = page.Instance.ID
  const read = roomApi.endpoints.turns.useQuery(
    {
      path: page.Path,
      room,
      thread: page.Thread.ID,
      me: page.Me,
      stream: page.Stream,
      live: page.Live,
      settings: page.Settings.Mark,
    },
    // The turns are kept current by the room itself, which checks again when the person comes back; a refetch on focus could
    // land after a frame and put back an older list.
    { refetchOnFocus: false }
  )
  // The conversation has its own connection once its turns are read; the room being live is another conversation's say nothing of it.
  const online =
    useAppSelector((all) => all.rooms[room]?.connection === "live") &&
    read.currentData !== undefined
  const here = useAppSelector((all) => all.rooms[room]?.here ?? noone)
  return {
    turns: read.data ?? {
      Turns: page.Turns,
      Version: page.Version,
      Settings: page.Settings.Mark,
    },
    online,
    here,
    say: (text) => sayInRoom(page.Path, text),
    // Only a room's socket can stop a reply; a conversation with one agent stops it by its form.
    stop: (ref) =>
      page.Instance.Room ? stopInRoom(page.Path, ref) : Promise.resolve(false),
    typed: () => typedInRoom(page.Path),
  }
}

// useTypists is who else is typing in a room now. Someone typing is shown for five seconds after they last were, so the time is
// followed, once a second, while anyone has been typing; only what draws the names reads it, so nothing else is drawn again.
export function useTypists(room: string): string[] {
  const typists = useAppSelector((all) => all.rooms[room]?.typists ?? nobody)
  const [now, setNow] = useState(() => Date.now())
  const someone = Object.keys(typists).length > 0
  useEffect(() => {
    if (!someone) return
    const tick = window.setInterval(() => setNow(Date.now()), 1_000)
    return () => window.clearInterval(tick)
  }, [someone])
  return Object.values(typists)
    .filter((typist) => typist.until > now)
    .map((typist) => typist.name)
}
