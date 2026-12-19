import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { api } from "@/store/api"
import { roomApi, type RoomArg } from "@/store/room-live"

// The real centrifuge client, over a socket that never answers: what counts is whether a transport is opened again.
let opened = 0
class SilentSocket {
  static CONNECTING = 0
  static OPEN = 1
  static CLOSING = 2
  static CLOSED = 3
  readyState = 0
  onopen: (() => void) | null = null
  onclose: ((e: unknown) => void) | null = null
  onerror: (() => void) | null = null
  onmessage: (() => void) | null = null
  constructor() {
    opened += 1
  }
  send() {}
  close() {
    this.readyState = 3
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
  opened = 0
})

const room: RoomArg = {
  path: "/instances/r/threads/1",
  room: "r",
  thread: "1",
  me: "ada@acme.com",
  stream: { Path: "/s", Seq: 1, Epoch: "e" },
  live: { Path: "/live/r" },
  settings: "s",
}
const snapshot: TurnsData = {
  Turns: [turnOf("t1")],
  Version: "v1",
  Settings: "s",
}

function pageEvent(name: string, persisted: boolean) {
  const event = new Event(name)
  Object.defineProperty(event, "persisted", { value: persisted })
  window.dispatchEvent(event)
}

describe("review 67: a page restored from the back-forward cache", () => {
  // The centrifuge client closes its own transport on a cached pagehide and reconnects on the pageshow that restores it, but only
  // while it is connecting; pause() calls disconnect(), which ends that, so a restored page is left without a socket.
  it("opens its socket again when the page is restored", async () => {
    vi.stubGlobal("WebSocket", SilentSocket)
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(snapshot)))
    )
    const store = makeStore()
    const turns = store.dispatch(roomApi.endpoints.turns.initiate(room))
    await turns
    await vi.waitFor(() => expect(opened).toBe(1))
    pageEvent("pagehide", true)
    pageEvent("pageshow", true)
    await new Promise((resolve) => setTimeout(resolve, 1_500))
    expect(opened).toBeGreaterThan(1)
    turns.unsubscribe()
  })
})

describe("review 67: turns read after the page, with other settings", () => {
  // The page was drawn with settings "s" (arg.settings). The settings changed before the turns were first read, so the turns say
  // "s2" from the start. The snapshot compares only with what the cache held, which is already "s2", so the page around the turns
  // stays as it was drawn, and the settings in it are never read again.
  it("reads the page again when the first turns say other settings than it was drawn with", async () => {
    const asked: string[] = []
    vi.stubGlobal(
      "fetch",
      vi.fn(async (address: string) => {
        asked.push(address)
        if (address.endsWith("/version")) return new Response("v2")
        if (address.endsWith("/turns"))
          return new Response(
            JSON.stringify({ ...snapshot, Version: "v1", Settings: "s2" })
          )
        return new Response(JSON.stringify({ Settings: { Mark: "s" } }))
      })
    )
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] })
    const open = { ...room, stream: null, live: null }
    const store = makeStore()
    const turns = store.dispatch(roomApi.endpoints.turns.initiate(open))
    const page = store.dispatch(
      api.endpoints.page.initiate(`/app/api${open.path}`)
    )
    await turns
    await page
    await vi.advanceTimersByTimeAsync(3_100)
    await vi.advanceTimersByTimeAsync(100)
    const reads = asked.filter((a) => a === `/app/api${open.path}`).length
    const taken = asked.filter((a) => a.endsWith("/turns")).length
    vi.useRealTimers()
    expect(taken).toBe(2)
    expect(reads).toBe(2)
    turns.unsubscribe()
    page.unsubscribe()
  })
})
