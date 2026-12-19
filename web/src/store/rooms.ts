import { createSlice, type PayloadAction } from "@reduxjs/toolkit"

import {
  applyReply,
  type LiveReply,
  type ReplyFrame,
} from "@/domain/live-reply"
import type { Present } from "@/lib/room-socket"

// A room's live connection is in one of these states, and in no other: connecting before it first subscribes, live while its
// stream is subscribed, offline while it tries again, and removed once the person is taken out of the room or it is gone. A
// conversation that is not a room has no stream, and stays connecting; what it follows is its live channel.
export type Connection = "connecting" | "live" | "offline" | "removed"

export interface RoomState {
  connection: Connection
  // following says the live channel is subscribed, so the replies being written are told as they change.
  following: boolean
  // replies are the replies being written, by turn, as the live channel or a snapshot last told them.
  replies: Record<string, LiveReply>
  here: Present[]
  // typists are who is typing, and until when they are shown as typing.
  typists: Record<string, { name: string; until: number }>
}

const opened = (): RoomState => ({
  connection: "connecting",
  following: false,
  replies: {},
  here: [],
  typists: {},
})

export const rooms = createSlice({
  name: "rooms",
  initialState: {} as Record<string, RoomState>,
  reducers: {
    connecting(state, action: PayloadAction<string>) {
      state[action.payload] = opened()
    },
    connected(state, action: PayloadAction<{ room: string; live: boolean }>) {
      const room = state[action.payload.room]
      if (room && room.connection !== "removed")
        room.connection = action.payload.live ? "live" : "offline"
    },
    following(state, action: PayloadAction<{ room: string; live: boolean }>) {
      const room = state[action.payload.room]
      if (room) room.following = action.payload.live
    },
    // replied puts a reply's news in place; a reply that ended is forgotten.
    replied(state, action: PayloadAction<{ room: string; frame: ReplyFrame }>) {
      const room = state[action.payload.room]
      const frame = action.payload.frame
      if (!room) return
      if (frame.done) delete room.replies[frame.turn]
      else
        room.replies[frame.turn] = applyReply(room.replies[frame.turn], frame)
    },
    removed(state, action: PayloadAction<string>) {
      const room = state[action.payload]
      if (room) room.connection = "removed"
    },
    present(state, action: PayloadAction<{ room: string; here: Present[] }>) {
      const room = state[action.payload.room]
      if (room) room.here = action.payload.here
    },
    typing(
      state,
      action: PayloadAction<{
        room: string
        who: string
        name: string
        until: number
      }>
    ) {
      const room = state[action.payload.room]
      if (room)
        room.typists[action.payload.who] = {
          name: action.payload.name,
          until: action.payload.until,
        }
    },
    closed(state, action: PayloadAction<string>) {
      delete state[action.payload]
    },
  },
})
