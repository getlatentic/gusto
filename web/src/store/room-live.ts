import type { ThunkDispatch, UnknownAction } from "@reduxjs/toolkit"

import type { ReplyFrame } from "@/domain/live-reply"
import { meaningOf, pending, putTurn } from "@/domain/live-room"
import { RoomSocket, type RoomEvents } from "@/lib/room-socket"
import type { LiveFrame, TurnsData } from "@/pages/conversation/types"
import { api } from "@/store/api"
import { rooms } from "@/store/rooms"
import { withBase } from "@/lib/base"

// RoomArg is the conversation whose turns are read: its page's address, and when the live layer is on, where its socket opens
// and, for a room, where its stream stood when the page was read. The turns are kept by address alone, so reading the page
// again does not open a second socket.
export interface RoomArg {
  path: string
  room: string
  thread: string
  me: string
  stream: { Path: string; Seq: number; Epoch: string } | null
  live: { Path: string } | null
  // settings is the room's settings as the page was drawn with them; a snapshot that says otherwise reads the page again.
  settings: string
}

type Dispatch = ThunkDispatch<unknown, unknown, UnknownAction>
type Snapshot = ReturnType<typeof snapshotter>

export const turnsPath = (path: string) => `/app/api${path}/turns`
const pageTag = (path: string) => ({
  type: "Page" as const,
  id: `/app/api${path}`,
})

// sockets are the open rooms' connections, by room, for what the page says and stops over them; snapshots take an open
// conversation's turns again, by its address.
const sockets = new Map<string, RoomSocket>()
const snapshots = new Map<string, Snapshot>()

export const roomApi = api.injectEndpoints({
  endpoints: (build) => ({
    turns: build.query<TurnsData, RoomArg>({
      query: (arg) => turnsPath(arg.path),
      serializeQueryArgs: ({ queryArgs }) => queryArgs.path,
      providesTags: (_data, _error, arg) => [
        { type: "Page", id: turnsPath(arg.path) },
      ],
      // While a conversation is open, it is kept as it is now: over its socket when the live layer is on, and by asking every few
      // seconds whether it moved on when it is off, or when the socket is down.
      async onCacheEntryAdded(
        arg,
        {
          dispatch,
          cacheDataLoaded,
          cacheEntryRemoved,
          updateCachedData,
          getCacheEntry,
        }
      ) {
        const snapshot = snapshotter(arg, dispatch, updateCachedData)
        try {
          await cacheDataLoaded
        } catch {
          return
        }
        snapshots.set(arg.path, snapshot)
        const socket = arg.live ? openSocket(arg, dispatch, snapshot) : null
        const stopChecking = keepChecking(
          arg,
          socket,
          snapshot,
          () => getCacheEntry().data
        )
        await cacheEntryRemoved
        stopChecking()
        socket?.close()
        sockets.delete(arg.room)
        snapshots.delete(arg.path)
        dispatch(rooms.actions.closed(arg.room))
      },
    }),
  }),
})

// openSocket opens the conversation's socket and keeps the store told of what it hears.
function openSocket(
  arg: RoomArg,
  dispatch: Dispatch,
  snapshot: Snapshot
): RoomSocket {
  dispatch(rooms.actions.connecting(arg.room))
  const socket: RoomSocket = new RoomSocket(
    {
      room: arg.room,
      thread: arg.thread,
      me: arg.me,
      path: arg.live!.Path,
      stream: arg.stream,
      versionPath: `${arg.path}/version`,
    },
    roomEvents(arg, dispatch, snapshot, () => socket)
  )
  sockets.set(arg.room, socket)
  socket.start()
  return socket
}

// roomEvents is what the store does with what a conversation's socket hears.
function roomEvents(
  arg: RoomArg,
  dispatch: Dispatch,
  snapshot: Snapshot,
  socket: () => RoomSocket
): RoomEvents {
  const room = arg.room
  return {
    onFrame: (frame) => {
      snapshot.apply(frame)
      socket().seen()
    },
    onLost: () => void snapshot.take(),
    onOnline: (live) => dispatch(rooms.actions.connected({ room, live })),
    onFollowing: (live) => dispatch(rooms.actions.following({ room, live })),
    onReply: (frame) => {
      dispatch(rooms.actions.replied({ room, frame }))
      if (endsTheReply(arg, frame)) void snapshot.take()
    },
    onRemoved: () => {
      dispatch(rooms.actions.removed(room))
      window.location.assign(withBase("/chat"))
    },
    onPresence: (here) => dispatch(rooms.actions.present({ room, here })),
    onTyping: (who, name) =>
      dispatch(
        rooms.actions.typing({ room, who, name, until: Date.now() + 5_000 })
      ),
  }
}

// endsTheReply says a frame ends the reply of this conversation when it is not a room. A room's stream already carries the
// finished turn; a conversation with one agent reads its turns again, which say what the reply came to, and the page follows
// them (see useReplyEnded).
function endsTheReply(arg: RoomArg, frame: ReplyFrame): boolean {
  return Boolean(frame.done) && !arg.stream && frame.thread === arg.thread
}

// keepChecking asks now and then whether the conversation moved on without the page being told: every three seconds without a
// live socket, and with one, every ten while a reply is written and every thirty otherwise, since a socket can go quiet without
// saying so. It checks again when the person comes back. It gives what stops it.
function keepChecking(
  arg: RoomArg,
  socket: RoomSocket | null,
  snapshot: Snapshot,
  turnsNow: () => TurnsData | undefined
): () => void {
  const told = () =>
    Boolean(socket && (arg.stream ? socket.online : socket.following))
  const check = async () => {
    if (document.hidden) return
    const answer = await fetch(withBase(`${arg.path}/version`), {
      credentials: "same-origin",
      cache: "no-store",
    }).catch(() => null)
    if (answer?.ok && (await answer.text()) !== turnsNow()?.Version)
      void snapshot.take()
  }
  let ticks = 0
  const every = window.setInterval(() => {
    ticks += 1
    if (ticks % checkEvery(told(), pending(turnsNow()?.Turns ?? [])) === 0)
      void check()
  }, 1_000)
  const back = () => {
    if (document.hidden) return
    void check()
    socket?.seen()
  }
  const leave = () => socket?.close()
  document.addEventListener("visibilitychange", back)
  window.addEventListener("online", back)
  window.addEventListener("pagehide", leave)
  return () => {
    window.clearInterval(every)
    document.removeEventListener("visibilitychange", back)
    window.removeEventListener("online", back)
    window.removeEventListener("pagehide", leave)
  }
}

// checkEvery is how many seconds go between checks.
export function checkEvery(told: boolean, replying: boolean): number {
  if (!told) return 3
  return replying ? 10 : 30
}

// snapshotter takes the whole conversation again. Frames that arrive while it is taken are held and put after it, since the
// snapshot may be older than they are.
function snapshotter(
  arg: RoomArg,
  dispatch: Dispatch,
  updateCachedData: (recipe: (draft: TurnsData) => TurnsData | void) => void
) {
  let taking = false
  let held: LiveFrame[] = []
  const put = (frame: LiveFrame) => {
    const meaning = meaningOf(frame, arg.thread)
    if (meaning.kind === "reload") window.location.reload()
    else if (meaning.kind === "snapshot") void take()
    else if (meaning.kind === "put") {
      updateCachedData((draft) => {
        draft.Turns = putTurn(draft.Turns ?? [], meaning.turn)
        if (frame.ver) draft.Version = frame.ver
      })
    }
  }
  const take = async () => {
    if (taking) return
    taking = true
    try {
      const fresh = await dispatch(
        roomApi.endpoints.turns.initiate(arg, {
          forceRefetch: true,
          subscribe: false,
        })
      ).unwrap()
      // The room's settings are drawn with the page around the turns, so a change to them reads the page again.
      if (fresh.Settings && fresh.Settings !== arg.settings) {
        dispatch(api.util.invalidateTags([pageTag(arg.path)]))
      }
    } catch {
      // The next check takes it again.
    } finally {
      taking = false
      const later = held
      held = []
      later.forEach(put)
    }
  }
  return {
    apply: (frame: LiveFrame) => (taking ? held.push(frame) : put(frame)),
    take,
  }
}

// takeTurnsAgain reads an open conversation's turns again, safely among the frames its socket is putting in place.
export function takeTurnsAgain(path: string): Promise<void> {
  return snapshots.get(path)?.take() ?? Promise.resolve()
}

// say sends words to the room over its socket, and resends under the same id when the same words are sent again unanswered.
export function sayInRoom(room: string, text: string): Promise<void> {
  const socket = sockets.get(room)
  return socket
    ? socket.say(text)
    : Promise.reject(new Error("The room is not connected."))
}

// stopInRoom asks a reply to stop over the socket, and says whether the server did.
export function stopInRoom(room: string, ref: string): Promise<boolean> {
  return sockets.get(room)?.stop(ref) ?? Promise.resolve(false)
}

export function typedInRoom(room: string) {
  sockets.get(room)?.typing()
}
