import { describe, expect, it } from "vitest"

import { pieces } from "@/domain/mentions"

describe("review76", () => {
  // The server never reads an empty name as a mention (mentionAt requires name != ""), but pieces draws a lone @ as one.
  it("an empty name makes no mention of a lone @", () => {
    const drawn = pieces("mail @ noon", [""])
    expect(drawn.filter((piece) => piece.mention)).toEqual([])
  })
})
