import { useLayoutEffect, useRef, type RefObject } from "react"

import { moves } from "@/motion/calm"
import { useMotionScope } from "@/motion/use-motion-scope"

// freshIn is each element of a container marked data-arrive-id whose id is not among those seen before.
function freshIn(container: HTMLElement, before: Set<string>): HTMLElement[] {
  return [
    ...container.querySelectorAll<HTMLElement>("[data-arrive-id]"),
  ].filter((element) => !before.has(element.dataset.arriveId ?? ""))
}

// useArrivals brings in each element of a container marked data-arrive-id whose id was not there before, such as a message or a
// step of a reply as it comes. What was there when the container was first drawn appears as it is.
export function useArrivals(
  container: RefObject<HTMLElement | null>,
  ids: readonly string[]
) {
  const seen = useRef<Set<string> | null>(null)
  const play = useMotionScope()
  const key = ids.join("\n")
  useLayoutEffect(() => {
    const before = seen.current
    seen.current = new Set(key.split("\n"))
    if (!before || !container.current || !moves()) return
    const fresh = freshIn(container.current, before)
    if (fresh.length === 0) return
    play(({ gsap, settle, ease }) =>
      gsap.from(fresh, {
        opacity: 0,
        y: 8,
        duration: settle,
        ease,
        stagger: 0.04,
        clearProps: "opacity,transform",
      })
    )
  }, [container, key, play])
}
