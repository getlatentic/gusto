import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { api } from "@/store/api"
import { roomApi, type RoomArg } from "@/store/room-live"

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

describe("review 66: a page put away and brought back", () => {
  // pagehide lets the socket go so the page can enter the back-forward cache; when the page is restored its timers run again
  // but the socket stays closed. A closed socket reports nothing, so the room still says live and the check runs every thirty
  // seconds as if the socket were telling it, though nothing is.
  it("does not say live once its socket was let go on pagehide", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify(snapshot)))
    )
    const store = makeStore()
    const turns = store.dispatch(roomApi.endpoints.turns.initiate(room))
    await turns
    await vi.waitFor(() =>
      expect(store.getState().rooms.r?.connection).toBe("live")
    )
    window.dispatchEvent(new Event("pagehide"))
    expect(store.getState().rooms.r?.connection).not.toBe("live")
    turns.unsubscribe()
  })
})

describe("review 66: settings changed from this page", () => {
  // A change made on the page reads the page again, which draws the new settings, and the turns are read again with it. The
  // turns' listener keeps the settings it was opened with and only compares them in a snapshot, so the next snapshot reads the
  // page a second time for the one change.
  it("reads the page once for a change it made itself", async () => {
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
    const open = { ...room, stream: null, live: null }
    const turns = store.dispatch(roomApi.endpoints.turns.initiate(open))
    const page = store.dispatch(
      api.endpoints.page.initiate(`/app/api${open.path}`)
    )
    await turns
    await page
    const pageReads = () =>
      asked.filter((a) => a === `/app/api${open.path}`).length
    expect(pageReads()).toBe(1)
    // The person changes the settings; the form's refresh marks every page stale.
    version = 2
    settings = "s2"
    store.dispatch(api.util.invalidateTags(["Page"]))
    await vi.waitFor(() => expect(pageReads()).toBe(2))
    const again = store.dispatch(
      roomApi.endpoints.turns.initiate({ ...open, settings: "s2" })
    )
    await again
    // Something else changes the turns; the settings are the same as the page was just drawn with.
    version = 3
    await vi.advanceTimersByTimeAsync(3_100)
    await vi.advanceTimersByTimeAsync(100)
    expect(pageReads()).toBe(2)
    turns.unsubscribe()
    again.unsubscribe()
    page.unsubscribe()
  })
})
