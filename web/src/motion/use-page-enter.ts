import { useLayoutEffect, useRef, type RefObject } from "react"

import { moves } from "@/motion/calm"
import { useMotionScope } from "@/motion/use-motion-scope"

// usePageEnter fades the page in a container in when it changes to another, which key names. The first page drawn appears as
// it is, as does a page that only changed its query, such as a filter.
export function usePageEnter(
  container: RefObject<HTMLElement | null>,
  key: string
) {
  const shown = useRef<string | null>(null)
  const play = useMotionScope()
  useLayoutEffect(() => {
    const before = shown.current
    shown.current = key
    const element = container.current
    if (before === null || before === key || !element || !moves()) return
    play(({ gsap, quick, ease }) =>
      gsap.fromTo(
        element,
        { opacity: 0, y: 6 },
        {
          opacity: 1,
          y: 0,
          duration: quick,
          ease,
          overwrite: true,
          clearProps: "opacity,transform",
        }
      )
    )
  }, [container, key, play])
}
