import { createSlice, type PayloadAction } from "@reduxjs/toolkit"

// commentNotes is, by conversation, what became of a comment on a turn's changes that ended where the person could not see it:
// its view was closed or hidden while it sent. The conversation tells it until the person puts it away.
export const commentNotes = createSlice({
  name: "commentNotes",
  initialState: {} as Record<string, string>,
  reducers: {
    told(
      state,
      action: PayloadAction<{ conversation: string; words: string }>
    ) {
      state[action.payload.conversation] = action.payload.words
    },
    dismissed(state, action: PayloadAction<string>) {
      delete state[action.payload]
    },
  },
})
