import { describe, expect, it } from "vitest"

import { commentNotes } from "@/store/comment-notes"

describe("comment notes", () => {
  it("keep the latest note of each conversation until it is put away", () => {
    const { told, dismissed } = commentNotes.actions
    let state = commentNotes.reducer(
      undefined,
      told({ conversation: "/a", words: "first" })
    )
    state = commentNotes.reducer(
      state,
      told({ conversation: "/a", words: "second" })
    )
    state = commentNotes.reducer(
      state,
      told({ conversation: "/b", words: "other" })
    )
    expect(state).toEqual({ "/a": "second", "/b": "other" })
    expect(commentNotes.reducer(state, dismissed("/a"))).toEqual({
      "/b": "other",
    })
  })
})
