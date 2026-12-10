import { useEffect, useEffectEvent, useRef, useSyncExternalStore } from "react"

import { withBase } from "@/lib/base"

// useLiveRefresh calls onWritten each time the server says new calls were written, while following is true and the page is in
// view. The words carry no calls: the page reads its data again, with its own filter. Each time the stream opens again after the
// first, after it dropped, after following was turned back on or after the page came back into view, calls may have been written
// unheard, so the page is read again then too. onEnded is called when the server turns the stream away for good.
export function useLiveRefresh(
  live: string,
  following: boolean,
  onWritten: () => void,
  onEnded: () => void
) {
  const written = useEffectEvent(onWritten)
  const ended = useEffectEvent(onEnded)
  const visible = useSyncExternalStore(onVisibility, pageVisible)
  const openedBefore = useRef(false)
  useEffect(() => {
    if (!live || !following || !visible) return
    const stream = new EventSource(withBase(live))
    stream.addEventListener("ready", () => {
      if (openedBefore.current) written()
      openedBefore.current = true
    })
    stream.addEventListener("written", () => written())
    stream.addEventListener("error", () => {
      if (stream.readyState === EventSource.CLOSED) ended()
    })
    return () => stream.close()
  }, [live, following, visible])
}

function onVisibility(changed: () => void): () => void {
  document.addEventListener("visibilitychange", changed)
  return () => document.removeEventListener("visibilitychange", changed)
}

function pageVisible(): boolean {
  return document.visibilityState === "visible"
}
