import { describe, expect, it } from "vitest"

import {
  doingWords,
  finishedStepsShown,
  isChatDetail,
  liveItemsShown,
  replyShown,
} from "@/domain/chat-detail"

const said = (text: string) => ({ kind: "said" as const, text })
const step = (what: string, went?: "worked" | "failed") => ({
  kind: "step" as const,
  what,
  failed: went === "failed",
  worked: went === "worked",
})

describe("liveItemsShown", () => {
  const items = [
    said("Looking."),
    step("Read", "worked"),
    step("Ran", "failed"),
    said("Fixing."),
    step("Edited", "worked"),
    step("Searched"),
  ]

  it("shows everything when every step is chosen", () => {
    expect(liveItemsShown(items, "all")).toEqual(items)
  })

  it("keeps words and every step not said to have worked: failed, running, or from an agent that never says", () => {
    expect(liveItemsShown(items, "failed")).toEqual([
      said("Looking."),
      step("Ran", "failed"),
      said("Fixing."),
      step("Searched"),
    ])
  })

  it("keeps only words when no steps are chosen", () => {
    expect(liveItemsShown(items, "none")).toEqual([
      said("Looking."),
      said("Fixing."),
    ])
  })

  it("shows nothing of the way in Zen", () => {
    expect(liveItemsShown(items, "zen")).toEqual([])
  })
})

describe("finishedStepsShown", () => {
  const steps = [
    { What: "Read", Worked: true },
    { What: "Ran", Failed: true },
    { What: "Searched" },
  ]

  it("never hides a failed step, or one not said to have worked, unless steps are off", () => {
    expect(finishedStepsShown(steps, "all")).toHaveLength(3)
    expect(finishedStepsShown(steps, "failed")).toEqual([steps[1], steps[2]])
    expect(finishedStepsShown(steps, "none")).toEqual([])
    expect(finishedStepsShown(steps, "zen")).toEqual([])
  })
})

describe("doingWords", () => {
  it("says what it waits for first, and the step only when steps show", () => {
    expect(doingWords("zen", "Waiting for a computer", "Read")).toBe(
      "Waiting for a computer"
    )
    expect(doingWords("all", undefined, "Read")).toBe("Read")
    expect(doingWords("none", undefined, "Read")).toBe("Working")
    expect(doingWords("failed", undefined, undefined)).toBe("Working")
  })
})

describe("replyShown", () => {
  const turn = { ReplyHTML: "<p>All</p>", FinalHTML: "<p>Last</p>" }

  it("shows the last words in Zen when they are known, and all of it otherwise", () => {
    expect(replyShown(turn, "zen")).toBe("<p>Last</p>")
    expect(replyShown(turn, "all")).toBe("<p>All</p>")
    expect(replyShown({ ReplyHTML: "<p>All</p>", FinalHTML: "" }, "zen")).toBe(
      "<p>All</p>"
    )
  })
})

it("knows a kept choice from anything else", () => {
  expect(isChatDetail("zen")).toBe(true)
  expect(isChatDetail("loud")).toBe(false)
  expect(isChatDetail(null)).toBe(false)
})
