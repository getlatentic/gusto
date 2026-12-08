// The app's motion is gsap, which no page needs to draw, so it stays out of the first download: it is fetched once the page is
// drawn and the browser is idle, or the first time something asks to move, whichever is sooner.
export type Motion = typeof import("@/motion/gsap")

let loaded: Motion | null = null
let loading: Promise<Motion> | null = null

// loadMotion fetches gsap and its Flip plugin once; every later call shares that fetch.
export function loadMotion(): Promise<Motion> {
  loading ??= import("@/motion/gsap").then((motion) => (loaded = motion))
  return loading
}

// motionNow is gsap if it has come, or null while it is on its way, which it starts fetching. A change made before it comes is
// drawn without motion, as a person who asked for less motion would see it.
export function motionNow(): Motion | null {
  if (!loaded) void loadMotion()
  return loaded
}

// preloadMotionWhenIdle fetches gsap after the page has drawn, when the browser has nothing better to do, so it is there by the
// first time a person moves between pages.
export function preloadMotionWhenIdle() {
  const fetch = () => void loadMotion()
  if (typeof requestIdleCallback === "function")
    requestIdleCallback(fetch, { timeout: 2000 })
  else setTimeout(fetch, 200)
}
