import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { api } from "@/store/api"
import { roomApi, type RoomArg } from "@/store/room-live"

// A stand-in for Centrifuge that behaves as the library does where it matters here: a subscription subscribes at once, and
// disconnect() moves every subscribed subscription to "subscribing" (the library's _clearConnectedState).
vi.mock("centrifuge", () => {
  class Sub {
    state = "idle"
    handlers: Record<string, ((ctx: unknown) => void)[]> = {}
    on(name: string, fn: (ctx: unknown) => void) {
      ;(this.handlers[name] ??= []).push(fn)
    }
    emit(name: string, ctx: unknown = {}) {
      this.handlers[name]?.forEach((fn) => fn(ctx))
    }
    subscribe() {
      this.state = "subscribed"
      this.emit("subscribed")
    }
    presence() {
      return Promise.resolve({ clients: {} })
    }
  }
  class Centrifuge {
    subs: Sub[] = []
    on() {}
    newSubscription() {
      const sub = new Sub()
      this.subs.push(sub)
      return sub
    }
    connect() {}
    disconnect() {
      for (const sub of this.subs)
        if (sub.state === "subscribed") {
          sub.state = "subscribing"
          sub.emit("subscribing")
        }
    }
  }
  return { Centrifuge }
})

afterEach(() => {
  vi.useRealTimers()
  vi.unstubAllGlobals()
})

const arg = (thread: string): RoomArg => ({
  path: `/instances/r/threads/${thread}`,
  room: "r",
  thread,
  me: "ada@acme.com",
  stream: null,
  live: { Path: "/live/r" },
  settings: "s",
})
const snapshot: TurnsData = {
  Turns: [turnOf("t1")],
  Version: "v1",
  Settings: "s",
}

describe("review 65: two conversations of one agent, one let go", () => {
  // The live channel is the agent's, so both conversations' sockets follow it; letting one go tells the room's state that the
  // channel is not followed, though the other conversation's socket still follows it.
  it("keeps following the live channel for the conversation still open", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(snapshot)))
    )
    const store = makeStore()
    const first = store.dispatch(roomApi.endpoints.turns.initiate(arg("1")))
    const second = store.dispatch(roomApi.endpoints.turns.initiate(arg("2")))
    await first
    await second
    await vi.waitFor(() =>
      expect(store.getState().rooms.r?.following).toBe(true)
    )
    vi.useFakeTimers({
      toFake: ["setTimeout", "setInterval", "clearTimeout", "clearInterval"],
    })
    second.unsubscribe()
    await vi.advanceTimersByTimeAsync(61_000)
    expect(store.getState().rooms.r).toBeDefined()
    expect(store.getState().rooms.r?.following).toBe(true)
    first.unsubscribe()
  })
})

describe("review 65: a conversation whose settings changed while it stayed open", () => {
  // The turns' listener keeps the arguments it was opened with, so a snapshot that says the settings are the new ones is told
  // apart from the old ones for as long as the conversation stays open: every later snapshot reads the page again too.
  it("reads the page again once for a change of settings, not at each later snapshot", async () => {
    let version = 1
    let settings = "s"
    const asked: string[] = []
    vi.stubGlobal(
      "fetch",
      vi.fn(async (address: string) => {
        asked.push(address)
        if (address.endsWith("/version")) return new Response(`v${version}`)
        if (address.endsWith("/turns"))
          return new Response(
            JSON.stringify({
              ...snapshot,
              Version: `v${version}`,
              Settings: settings,
            })
          )
        return new Response(JSON.stringify({ Settings: { Mark: settings } }))
      })
    )
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] })
    const store = makeStore()
    const open = { ...arg("1"), live: null }
    const turns = store.dispatch(roomApi.endpoints.turns.initiate(open))
    const page = store.dispatch(
      api.endpoints.page.initiate(`/app/api${open.path}`)
    )
    await turns
    await page
    const pageReads = () =>
      asked.filter((a) => a === `/app/api${open.path}`).length
    // The settings change once: the next snapshot says so, the page is read again and now draws the new settings.
    version = 2
    settings = "s2"
    await vi.advanceTimersByTimeAsync(3_100)
    await vi.waitFor(() => expect(pageReads()).toBe(2))
    const again = store.dispatch(
      roomApi.endpoints.turns.initiate({ ...open, settings: "s2" })
    )
    await again
    // The turns change again, the settings do not.
    version = 3
    await vi.advanceTimersByTimeAsync(3_100)
    await vi.advanceTimersByTimeAsync(100)
    expect(pageReads()).toBe(2)
    turns.unsubscribe()
    again.unsubscribe()
    page.unsubscribe()
  })
})
