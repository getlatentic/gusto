import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { LiveFrame, TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { roomApi, type RoomArg } from "@/store/room-live"

const opened: {
  events: Record<string, (...args: never[]) => void>
  closed: boolean
}[] = []
vi.mock("@/lib/room-socket", () => ({
  RoomSocket: class {
    online = true
    events: Record<string, (...args: never[]) => void>
    closed = false
    constructor(
      _place: unknown,
      events: Record<string, (...args: never[]) => void>
    ) {
      this.events = events
      opened.push(this)
    }
    start() {}
    seen() {}
    close() {
      this.closed = true
    }
  },
}))

const arg: RoomArg = {
  path: "/instances/r/threads/1",
  room: "r",
  thread: "1",
  me: "ada@acme.com",
  stream: { Path: "/live?room=r", Seq: 3, Epoch: "e" },
  live: { Path: "/live?room=r" },
  settings: "s",
}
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

describe("review 61: a conversation let go while a snapshot is out", () => {
  it("does not open the room again for a frame held while the snapshot was taken", async () => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] })
    let answer!: (response: Response) => void
    const fetched = vi.fn(async () => new Response(JSON.stringify(snapshot)))
    vi.stubGlobal("fetch", fetched)
    const store = makeStore()
    const read = store.dispatch(roomApi.endpoints.turns.initiate(arg))
    await read
    await vi.waitFor(() => expect(opened).toHaveLength(1))
    fetched.mockImplementationOnce(
      () => new Promise<Response>((resolve) => (answer = resolve))
    )
    opened[0].events.onLost()
    // A refresh frame arrives while the snapshot is out, and is held.
    opened[0].events.onFrame({
      v: 1,
      type: "refresh",
      room: "r",
      thread: "1",
      seq: 5,
    } as LiveFrame as never)
    read.unsubscribe()
    await vi.advanceTimersByTimeAsync(61_000)
    await vi.waitFor(() => expect(opened[0].closed).toBe(true))
    const socketsBefore = opened.length
    answer(new Response(JSON.stringify(snapshot)))
    await vi.advanceTimersByTimeAsync(100)
    expect([
      socketsBefore,
      opened.length,
      opened.filter((each) => !each.closed).length,
    ]).toEqual([1, 1, 0])
  })
})
