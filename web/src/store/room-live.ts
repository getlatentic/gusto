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

// sockets are the open conversations' connections, by the conversation's address, for what the page says and stops over them;
// snapshots take an open conversation's turns again, by the same address.
const sockets = new Map<string, RoomSocket>()
const snapshots = new Map<string, Snapshot>()

// openIn is the conversations of each room that are open, by address: a room is closed when the last of them is let go.
const openIn = new Map<string, Set<string>>()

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
          getState,
        }
      ) {
        const snapshot = snapshotter(arg, dispatch, updateCachedData, () =>
          pagesOf(getState(), arg)
        )
        try {
          await cacheDataLoaded
        } catch {
          return
        }
        snapshots.set(arg.path, snapshot)
        const mine = openIn.get(arg.room) ?? new Set<string>()
        mine.add(arg.path)
        openIn.set(arg.room, mine)
        const socket = arg.live ? openSocket(arg, dispatch, snapshot) : null
        const stopChecking = keepChecking(
          arg,
          socket,
          snapshot,
          () => getCacheEntry().data
        )
        await cacheEntryRemoved
        stopChecking()
        snapshot.stop()
        socket?.close()
        if (socket && sockets.get(arg.path) === socket) sockets.delete(arg.path)
        snapshots.delete(arg.path)
        mine.delete(arg.path)
        if (mine.size === 0) {
          openIn.delete(arg.room)
          dispatch(rooms.actions.closed(arg.room))
        }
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
  sockets.set(arg.path, socket)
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
  let asking = false
  let open = true
  const check = async () => {
    if (document.hidden || asking) return
    asking = true
    try {
      const answer = await fetch(withBase(`${arg.path}/version`), {
        credentials: "same-origin",
        cache: "no-store",
        signal: AbortSignal.timeout(5_000),
      }).catch(() => null)
      if (answer?.ok && (await answer.text()) !== turnsNow()?.Version && open)
        void snapshot.take()
    } catch {
      // The next tick asks again.
    } finally {
      asking = false
    }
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
  document.addEventListener("visibilitychange", back)
  window.addEventListener("online", back)
  return () => {
    open = false
    window.clearInterval(every)
    document.removeEventListener("visibilitychange", back)
    window.removeEventListener("online", back)
  }
}

// checkEvery is how many seconds go between checks.
export function checkEvery(told: boolean, replying: boolean): number {
  if (!told) return 3
  return replying ? 10 : 30
}

// pagesOf is the conversation's page as it is read now, one entry for each address it is read under (the address may carry a note
// in its query), with the settings mark each was drawn with (none when the page carries none, which is never told from the turns); a page not read yet is the one tag, drawn with the opening mark.
function pagesOf(state: unknown, arg: RoomArg): { id: string; mark: string }[] {
  const base = `/app/api${arg.path}`
  const read = api.util
    .selectInvalidatedBy(
      state as Parameters<typeof api.util.selectInvalidatedBy>[0],
      ["Page"]
    )
    .map((entry) => ({
      id: String(entry.originalArgs),
      data: api.endpoints.page.select(String(entry.originalArgs))(
        state as Parameters<ReturnType<typeof api.endpoints.page.select>>[0]
      ).data as { Settings?: { Mark?: string } } | undefined,
    }))
    .filter((entry) => entry.id === base || entry.id.startsWith(`${base}?`))
  if (read.length === 0) return [{ id: base, mark: arg.settings }]
  return read.map((entry) => ({
    id: entry.id,
    mark: entry.data?.Settings?.Mark ?? "",
  }))
}

// snapshotter takes the whole conversation again. Frames that arrive while it is taken are held and put after it, since the
// snapshot may be older than they are.
function snapshotter(
  arg: RoomArg,
  dispatch: Dispatch,
  updateCachedData: (recipe: (draft: TurnsData) => TurnsData | void) => void,
  pages: () => { id: string; mark: string }[]
) {
  let taking = false
  let stopped = false
  let held: LiveFrame[] = []
  const put = (frame: LiveFrame) => {
    if (stopped) return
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
    if (taking || stopped) return
    taking = true
    try {
      const fresh = await dispatch(
        roomApi.endpoints.turns.initiate(arg, {
          forceRefetch: true,
          subscribe: false,
        })
      ).unwrap()
      // The page around the turns is drawn with the settings it was read with; once it is read again it says the new ones.
      const stale = fresh.Settings
        ? pages().filter((page) => page.mark && page.mark !== fresh.Settings)
        : []
      if (stale.length > 0)
        dispatch(
          api.util.invalidateTags(
            stale.map((page) => ({ type: "Page" as const, id: page.id }))
          )
        )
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
    stop: () => {
      stopped = true
    },
  }
}

// takeTurnsAgain reads an open conversation's turns again, safely among the frames its socket is putting in place.
export function takeTurnsAgain(path: string): Promise<void> {
  return snapshots.get(path)?.take() ?? Promise.resolve()
}

// say sends words to the conversation over its socket, and resends under the same id when the same words are sent again unanswered.
export function sayInRoom(path: string, text: string): Promise<void> {
  const socket = sockets.get(path)
  return socket
    ? socket.say(text)
    : Promise.reject(new Error("The room is not connected."))
}

// stopInRoom asks a reply to stop over the socket, and says whether the server did.
export function stopInRoom(path: string, ref: string): Promise<boolean> {
  return sockets.get(path)?.stop(ref) ?? Promise.resolve(false)
}

export function typedInRoom(path: string) {
  sockets.get(path)?.typing()
}
