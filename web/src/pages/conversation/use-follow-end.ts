import { useLayoutEffect, useRef, type UIEvent } from "react"

// The page keeps following the end of the conversation while the person is within this many pixels of it.
export const followWithin = 96

// nearEnd says a scrolled region shows its end, or near enough that the person is reading what comes in.
export function nearEnd(at: {
  scrollHeight: number
  scrollTop: number
  clientHeight: number
}): boolean {
  return at.scrollHeight - at.scrollTop - at.clientHeight < followWithin
}

// useFollowEnd keeps a scrolled region at its end while its content grows: a turn coming in, and as much a reply drawn step by
// step, or a picture that loads. Someone who scrolls up to read is left where they are until they come back down. It gives the
// refs for the region and its content, and what the region does when it is scrolled.
export function useFollowEnd() {
  const region = useRef<HTMLDivElement>(null)
  const content = useRef<HTMLDivElement>(null)
  const following = useRef(true)
  // Keeping the end in view is the page's layout following its content, which only an effect can do.
  useLayoutEffect(() => {
    const inner = content.current
    const toEnd = () => {
      const at = region.current
      if (at && following.current) at.scrollTop = at.scrollHeight
    }
    toEnd()
    if (!inner || typeof ResizeObserver === "undefined") return
    const watch = new ResizeObserver(toEnd)
    watch.observe(inner)
    return () => watch.disconnect()
  }, [])
  const onScroll = (event: UIEvent<HTMLElement>) => {
    following.current = nearEnd(event.currentTarget)
  }
  return { region, content, onScroll }
}
