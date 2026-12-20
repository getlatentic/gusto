import { afterEach, describe, expect, it, vi } from "vitest"

import { turnOf } from "@/pages/conversation/fixture"
import type { TurnsData } from "@/pages/conversation/types"
import { makeStore } from "@/store"
import { api } from "@/store/api"
import { roomApi, takeTurnsAgain, type RoomArg } from "@/store/room-live"

afterEach(() => {
  vi.unstubAllGlobals()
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

async function pageReadsAfterSnapshots(pageBody: unknown, snapshots: number) {
  let reads = 0
  vi.stubGlobal(
    "fetch",
    vi.fn(async (address: string) => {
      if (address.endsWith("/turns"))
        return new Response(JSON.stringify(snapshot))
      reads += 1
      return new Response(JSON.stringify(pageBody))
    })
  )
  const store = makeStore()
  const turns = store.dispatch(roomApi.endpoints.turns.initiate(room))
  const page = store.dispatch(
    api.endpoints.page.initiate(`/app/api${room.path}`)
  )
  await turns
  await page
  for (let i = 0; i < snapshots; i++) {
    await takeTurnsAgain(room.path)
    await new Promise((r) => setTimeout(r, 30))
  }
  turns.unsubscribe()
  page.unsubscribe()
  return reads
}

describe("review 69: a snapshot does not read an unchanged page again", () => {
  it("reads the page once more at most when its mark already says the new settings", async () => {
    // The page already carries the settings the turns carry: no snapshot reads it again.
    expect(await pageReadsAfterSnapshots({ Settings: { Mark: "s2" } }, 3)).toBe(
      1
    )
  })
  it("does not read a page without a mark again on every snapshot", async () => {
    // The page read after the first snapshot cannot say its mark, so it is read again after each snapshot that follows.
    expect(await pageReadsAfterSnapshots({}, 3)).toBeLessThanOrEqual(2)
  })
})
