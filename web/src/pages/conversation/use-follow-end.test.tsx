import { fireEvent, render } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { nearEnd, useFollowEnd } from "@/pages/conversation/use-follow-end"

// grown are the callbacks of the ResizeObservers made, which the test calls as the browser would when the content grows.
const grown: (() => void)[] = []

afterEach(() => {
  grown.length = 0
  vi.unstubAllGlobals()
})

function Scrolled() {
  const { region, content, onScroll } = useFollowEnd()
  return (
    <div ref={region} data-testid="region" onScroll={onScroll}>
      <div ref={content} />
    </div>
  )
}

// sized gives the region the sizes jsdom does not lay out.
function sized(region: HTMLElement, scrollHeight: number) {
  Object.defineProperty(region, "scrollHeight", {
    configurable: true,
    value: scrollHeight,
  })
  Object.defineProperty(region, "clientHeight", {
    configurable: true,
    value: 400,
  })
}

describe("a conversation that follows its end", () => {
  it("stays at the end as a reply grows, and leaves someone reading further up where they are", () => {
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(told: () => void) {
          grown.push(told)
        }
        observe() {}
        disconnect() {}
      }
    )
    const { getByTestId } = render(<Scrolled />)
    const region = getByTestId("region")
    sized(region, 1000)
    grown[0]()
    expect(region.scrollTop).toBe(1000)

    region.scrollTop = 100
    fireEvent.scroll(region)
    sized(region, 1400)
    grown[0]()
    expect(region.scrollTop).toBe(100)

    region.scrollTop = 1000
    fireEvent.scroll(region)
    sized(region, 1800)
    grown[0]()
    expect(region.scrollTop).toBe(1800)
  })

  it("counts a little short of the end as the end", () => {
    expect(
      nearEnd({ scrollHeight: 1000, scrollTop: 520, clientHeight: 400 })
    ).toBe(true)
    expect(
      nearEnd({ scrollHeight: 1000, scrollTop: 300, clientHeight: 400 })
    ).toBe(false)
  })
})
