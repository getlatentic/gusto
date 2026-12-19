import type { MouseEvent } from "react"

// isPlainClick says whether a click is the one that follows a link inside the app: a modified or middle click is the browser's, to open
// the link in a new tab or window.
export function isPlainClick(event: MouseEvent): boolean {
  return (
    event.button === 0 &&
    !event.metaKey &&
    !event.ctrlKey &&
    !event.shiftKey &&
    !event.altKey
  )
}
