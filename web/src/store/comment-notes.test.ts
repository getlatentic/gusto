import { describe, expect, it } from "vitest"

import { commentNotes, mostNotes } from "@/store/comment-notes"

const { told, dismissed } = commentNotes.actions

describe("comment notes", () => {
  it("keep each note of a conversation until it is put away", () => {
    let state = commentNotes.reducer(
      undefined,
      told({ conversation: "/a", why: "one", words: "first" })
    )
    state = commentNotes.reducer(
      state,
      told({ conversation: "/a", why: "two", words: "second" })
    )
    state = commentNotes.reducer(
      state,
      told({ conversation: "/b", why: "three", words: "other" })
    )
    expect(state.by["/a"].map((note) => note.why)).toEqual(["one", "two"])
    state = commentNotes.reducer(
      state,
      dismissed({ conversation: "/a", id: state.by["/a"][0].id })
    )
    expect(state.by["/a"].map((note) => note.why)).toEqual(["two"])
    state = commentNotes.reducer(
      state,
      dismissed({ conversation: "/a", id: state.by["/a"][0].id })
    )
    expect(state.by["/a"]).toBeUndefined()
    expect(state.by["/b"]).toHaveLength(1)
  })

  it("keep only the latest notes of a conversation", () => {
    let state = commentNotes.reducer(undefined, { type: "" })
    for (let at = 0; at < mostNotes + 3; at++)
      state = commentNotes.reducer(
        state,
        told({ conversation: "/a", why: `${at}`, words: "" })
      )
    expect(state.by["/a"]).toHaveLength(mostNotes)
    expect(state.by["/a"][0].why).toBe("3")
  })
})
