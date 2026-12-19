import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { roomApi, type RoomArg } from "@/store/room-live"

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const arg: RoomArg = {
  path: "/instances/r/threads/1",
  room: "r",
  thread: "1",
  me: "ada@acme.com",
  stream: null,
  live: null,
  settings: "s",
}
const snapshot: TurnsData = {
  Turns: [turnOf("t1")],
  Version: "v1",
  Settings: "s",
}

describe("review 59: a conversation kept current by asking", () => {
  // A version check that never answers (a stalled connection) is asked again every three seconds, so the requests pile up on the
  // one host, which on HTTP/1.1 has six connections for the page to use.
  it("does not start another version check while one is still unanswered", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] })
    const fetched = vi.fn(async (address: string) =>
      address.endsWith("/version")
        ? new Promise<Response>(() => {})
        : new Response(JSON.stringify(snapshot))
    )
    vi.stubGlobal("fetch", fetched)
    const store = makeStore()
    const read = store.dispatch(roomApi.endpoints.turns.initiate(arg))
    await read
    await vi.waitFor(() => expect(fetched).toHaveBeenCalled())
    await vi.advanceTimersByTimeAsync(60_000)
    const checks = fetched.mock.calls.filter(([address]) =>
      address.endsWith("/version")
    )
    expect(checks.length).toBeLessThanOrEqual(1)
    read.unsubscribe()
  })
})
