import { configureStore } from "@reduxjs/toolkit"
import { setupListeners } from "@reduxjs/toolkit/query"
import { useDispatch, useSelector } from "react-redux"

import { api } from "@/store/api"
import { commentNotes } from "@/store/comment-notes"
import { rooms } from "@/store/rooms"

// makeStore is the app's one store: what it reads from the server, the live state of the rooms open, and what became of comments
// sent where the person could not see them. A test makes its own.
export function makeStore() {
  const store = configureStore({
    reducer: {
      [api.reducerPath]: api.reducer,
      rooms: rooms.reducer,
      commentNotes: commentNotes.reducer,
    },
    middleware: (defaults) => defaults().concat(api.middleware),
  })
  setupListeners(store.dispatch)
  return store
}

export type AppStore = ReturnType<typeof makeStore>
export type RootState = ReturnType<AppStore["getState"]>
export type AppDispatch = AppStore["dispatch"]

export const useAppDispatch = useDispatch.withTypes<AppDispatch>()
export const useAppSelector = useSelector.withTypes<RootState>()
