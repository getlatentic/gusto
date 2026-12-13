import { createSlice, type PayloadAction } from "@reduxjs/toolkit"

// mostNotes is how many notes a conversation keeps; past it, the oldest is put away.
export const mostNotes = 10

// CommentNoteData is one comment that was not sent: why, and the words it held, which went with the view it was written in.
export interface CommentNoteData {
  id: number
  why: string
  words: string
}

// commentNotes is, by conversation, each comment on a turn's changes that was not sent where the person could not see it: its
// view was closed or hidden while it sent. The conversation tells each until the person puts it away.
export const commentNotes = createSlice({
  name: "commentNotes",
  initialState: { next: 1, by: {} as Record<string, CommentNoteData[]> },
  reducers: {
    told(
      state,
      action: PayloadAction<{
        conversation: string
        why: string
        words: string
      }>
    ) {
      const { conversation, why, words } = action.payload
      const notes = state.by[conversation] ?? []
      notes.push({ id: state.next, why, words })
      state.next += 1
      state.by[conversation] = notes.slice(-mostNotes)
    },
    dismissed(
      state,
      action: PayloadAction<{ conversation: string; id: number }>
    ) {
      const { conversation, id } = action.payload
      const left = (state.by[conversation] ?? []).filter(
        (note) => note.id !== id
      )
      if (left.length > 0) state.by[conversation] = left
      else delete state.by[conversation]
    },
  },
})
