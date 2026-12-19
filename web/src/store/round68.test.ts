import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { api } from "@/store/api"
import { roomApi, type RoomArg } from "@/store/room-live"

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const room: RoomArg = {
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
  Settings: "s2",
}

describe("review 68: the page that carries a note in its address", () => {
  // The conversation page is cached under pagePath(location) = "/app/api" + pathname + search, so with "?note=..." in the address
  // the page's entry is "/app/api/instances/r/threads/1?note=hi". pageSettings and the Page tag both use the address without
  // the query, so a change of settings is neither noticed from the page's own mark nor does it read the page the person sees.
  it("reads the page on screen again when the settings changed", async () => {
    const asked: string[] = []
    vi.stubGlobal(
      "fetch",
      vi.fn(async (address: string) => {
        asked.push(address)
        if (address.endsWith("/version")) return new Response("v2")
        if (address.endsWith("/turns"))
          return new Response(JSON.stringify(snapshot))
        return new Response(JSON.stringify({ Settings: { Mark: "s" } }))
      })
    )
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] })
    const shown = `/app/api${room.path}?note=hi`
    const store = makeStore()
    const turns = store.dispatch(roomApi.endpoints.turns.initiate(room))
    const page = store.dispatch(api.endpoints.page.initiate(shown))
    await turns
    await page
    await vi.advanceTimersByTimeAsync(3_100)
    await vi.advanceTimersByTimeAsync(100)
    const reads = asked.filter((a) => a === shown).length
    turns.unsubscribe()
    page.unsubscribe()
    expect(reads).toBe(2)
  })
})
