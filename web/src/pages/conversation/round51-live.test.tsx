import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { roomApi, sayInRoom, type RoomArg } from "@/store/room-live"

const opened: { room: string; closed: boolean }[] = []
vi.mock("@/lib/room-socket", () => ({
  RoomSocket: class {
    online = true
    closed = false
    room: string
    constructor(place: { room: string }) {
      this.room = place.room
      opened.push(this)
    }
    start() {}
    seen() {}
    say() {
      return Promise.resolve()
    }
    close() {
      this.closed = true
    }
  },
}))

const argOf = (thread: string): RoomArg => ({
  path: `/instances/r/threads/${thread}`,
  room: "r",
  thread,
  me: "ada@acme.com",
  stream: { Path: "/live?room=r", Seq: 3, Epoch: "e" },
  live: { Path: "/live?room=r" },
  settings: "s",
})

const snapshot: TurnsData = {
  Turns: [turnOf("t1")],
  Version: "v1",
  Settings: "s",
}

afterEach(() => {
  opened.length = 0
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

describe("review 51: the live store", () => {
  // Two conversations of one room are read one after the other. The first stays in the store for the minute the unused data is
  // kept, then is removed, and its removal forgets the room: it takes the room's state and the socket the second one still
  // uses, so presence and typing go, and what is said in the second conversation is "not connected".
  it("keeps the room live for the conversation still open when another of the room is let go", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(snapshot)))
    )
    const store = makeStore()
    const first = store.dispatch(roomApi.endpoints.turns.initiate(argOf("1")))
    await first
    await vi.waitFor(() => expect(opened).toHaveLength(1))
    const second = store.dispatch(roomApi.endpoints.turns.initiate(argOf("2")))
    await second
    await vi.waitFor(() => expect(opened).toHaveLength(2))
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    first.unsubscribe()
    await vi.advanceTimersByTimeAsync(61_000)
    vi.useRealTimers()
    await vi.waitFor(() => expect(opened[0].closed).toBe(true))
    expect(opened[1].closed).toBe(false)
    expect(store.getState().rooms.r).toBeDefined()
    await expect(
      sayInRoom("/instances/r/threads/2", "hello")
    ).resolves.toBeUndefined()
    second.unsubscribe()
  })
})
