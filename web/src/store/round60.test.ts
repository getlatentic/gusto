import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { api } from "@/store/api"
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

describe("review 60: a conversation let go while its version check is out", () => {
  it("does not read the conversation again once nobody has it open", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] })
    let answer!: (response: Response) => void
    const fetched = vi.fn(async (address: string) =>
      address.endsWith("/version")
        ? new Promise<Response>((resolve) => (answer = resolve))
        : new Response(JSON.stringify(snapshot))
    )
    vi.stubGlobal("fetch", fetched)
    const store = makeStore()
    const read = store.dispatch(roomApi.endpoints.turns.initiate(arg))
    await read
    await vi.advanceTimersByTimeAsync(3_000)
    await vi.waitFor(() =>
      expect(
        fetched.mock.calls.filter(([a]) => a.endsWith("/version"))
      ).toHaveLength(1)
    )
    read.unsubscribe()
    store.dispatch(api.util.resetApiState())
    await vi.advanceTimersByTimeAsync(10)
    const before = fetched.mock.calls.filter(
      ([a]) => !a.endsWith("/version")
    ).length
    answer(new Response("v2"))
    await vi.advanceTimersByTimeAsync(50)
    const after = fetched.mock.calls.filter(
      ([a]) => !a.endsWith("/version")
    ).length
    // Nothing has the conversation open, so it is not read again, and a new interval does not start asking for its version.
    const checks = () =>
      fetched.mock.calls.filter(([a]) => a.endsWith("/version")).length
    const asked = checks()
    await vi.advanceTimersByTimeAsync(30_000)
    expect([after - before, checks() - asked]).toEqual([0, 0])
  })
})
