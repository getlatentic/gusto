import { useEffect, useEffectEvent } from "react"

import { withBase } from "@/lib/base"

// useLiveRefresh calls onWritten each time the server says new calls were written, while following is true. The words carry no
// calls: the page reads its data again, with its own filter. An EventSource reconnects by itself after the connection drops.
export function useLiveRefresh(
  live: string,
  following: boolean,
  onWritten: () => void
) {
  const written = useEffectEvent(onWritten)
  useEffect(() => {
    if (!live || !following) return
    const stream = new EventSource(withBase(live))
    stream.addEventListener("written", () => written())
    return () => stream.close()
  }, [live, following])
}
