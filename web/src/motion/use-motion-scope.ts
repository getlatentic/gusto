import { useCallback, useEffect, useRef } from "react"

import { motionNow, type Motion } from "@/motion/lazy"

type Play = (motion: Motion) => void

// useMotionScope gives a component a way to play gsap animations that are put back when it goes, as useGSAP does: each one is
// recorded in a gsap context the component keeps, and the context reverts on unmount. An animation asked for before gsap has
// come is skipped, and the page is drawn as it ends.
export function useMotionScope(): (play: Play) => void {
  const scope = useRef<gsap.Context | null>(null)
  useEffect(
    () => () => {
      scope.current?.revert()
      scope.current = null
    },
    []
  )
  return useCallback((play: Play) => {
    const motion = motionNow()
    if (!motion) return
    scope.current ??= motion.gsap.context(() => {})
    scope.current.add(() => play(motion))
  }, [])
}
