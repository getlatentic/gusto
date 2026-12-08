import { useCallback } from "react"

import { shellPath } from "@/lib/shell"
import { useAppDispatch } from "@/store"
import { api } from "@/store/api"
import { takeTurnsAgain } from "@/store/room-live"

export interface Refreshing {
  // turns reads the conversation's turns again too; false when they are what said the page is out of date.
  turns?: boolean
}

// useRefreshConversation reads again what a change in a conversation can show in: its page, its turns and the side list, and
// nothing else the app has read. Its turns are taken again among the frames its socket puts in place, never under them.
export function useRefreshConversation(
  path: string
): (refreshing?: Refreshing) => void {
  const dispatch = useAppDispatch()
  return useCallback(
    ({ turns = true }: Refreshing = {}) => {
      dispatch(
        api.util.invalidateTags([
          { type: "Page", id: `/app/api${path}` },
          { type: "Page", id: shellPath },
        ])
      )
      if (turns) void takeTurnsAgain(path)
    },
    [dispatch, path]
  )
}
