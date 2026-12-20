import { describe, expect, it } from "vitest"

import {
  applyReply,
  carried,
  elapsed,
  fromSnapshot,
  progressWords,
  type LiveItem,
  type LiveReply,
  type ReplyFrame,
} from "@/domain/live-reply"

const said = (text: string): LiveItem => ({ kind: "said", text })
const step = (what: string, detail = ""): LiveItem => ({
  kind: "step",
  what,
  detail,
})

const frame = (change: Partial<ReplyFrame>): ReplyFrame => ({
  v: 1,
  type: "reply",
  room: "r",
  thread: "1",
  turn: "t1",
  steps: 1,
  ...change,
})

const known: LiveReply = {
  thread: "1",
  turn: "t1",
  holding: "",
  what: "Read",
  detail: "brief.md",
  steps: 1,
  items: [said("Looking."), step("Read", "brief.md")],
  skip: 0,
  cut: false,
}

describe("a reply told as it changes", () => {
  it("keeps what it had and puts what changed after it", () => {
    const items = carried(known, {
      from: 2,
      items: [said("Now writing")],
      count: 3,
      skip: 0,
    })
    expect(items).toEqual([...known.items!, said("Now writing")])
    // What did not change is the very same, so what draws it is not drawn again.
    expect(items![0]).toBe(known.items![0])
  })

  it("replaces its last words as they grow", () => {
    const before = { ...known, items: [said("Look")] }
    expect(
      carried(before, { from: 0, items: [said("Looking.")], count: 1, skip: 0 })
    ).toEqual([said("Looking.")])
  })

  it("knows it missed something rather than show a list with a hole in it", () => {
    const change = { from: 3, items: [said("x")], count: 4, skip: 0 }
    expect(carried(known, change)).toBeNull()
    expect(carried(undefined, { ...change, from: 1 })).toBeNull()
    expect(carried(known, { ...change, from: 2, skip: 40 })).toBeNull()
    expect(carried(known, { ...change, from: 2, count: 9 })).toBeNull()
  })

  it("takes the whole list from a frame that starts it over", () => {
    expect(
      carried(undefined, { from: 0, items: [said("a")], count: 1, skip: 7 })
    ).toEqual([said("a")])
  })

  it("leaves a room's reply its list, and says the step it is on", () => {
    const next = applyReply(
      known,
      frame({ what: "Edit", detail: "page.tsx", steps: 2 })
    )
    expect(next.items).toBe(known.items)
    expect(progressWords(next)).toBe("Edit · step 2 page.tsx")
  })

  it("reads a reply the server gave when asked", () => {
    const reply = fromSnapshot("1", {
      turn: "t1",
      items: [said("a"), step("Read", "x.md"), said("b")],
      steps: 1,
      skip: 0,
      holding: "",
    })
    expect([reply.what, reply.detail, reply.items?.length]).toEqual([
      "Read",
      "x.md",
      3,
    ])
  })

  it("says how long it has taken as a clock does", () => {
    expect([elapsed(9), elapsed(61), elapsed(600)]).toEqual([
      "9s",
      "1m 01s",
      "10m 00s",
    ])
  })
})
