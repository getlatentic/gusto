import { act, screen, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import type { ReplyFrame } from "@/domain/live-reply"
import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, turnOf } from "@/pages/conversation/fixture"
import { renderPage } from "@/test/render"

// A stand-in for the conversation's socket, which the test drives as the server would.
const opened: { events: Record<string, (...args: never[]) => void> }[] = []
vi.mock("@/lib/room-socket", () => ({
  RoomSocket: class {
    online = false
    following = false
    events: Record<string, (...args: never[]) => void>
    constructor(
      _place: unknown,
      events: Record<string, (...args: never[]) => void>
    ) {
      this.events = events
      opened.push(this)
    }
    start() {}
    seen() {}
    close() {}
  },
}))

afterEach(() => {
  opened.length = 0
})

const page = conversationOf((page) => {
  page.Waiting = true
  page.Latest = "t2"
  page.Live = { Path: "/live?room=a" }
  page.Turns = [turnOf("t2", { Done: false, ReplyHTML: "" })]
})

function draw() {
  return renderPage(
    page.Path,
    "/instances/:id/threads/:thread",
    <ConversationPage />,
    {
      [page.Path]: page,
      [`${page.Path}/turns`]: {
        Turns: page.Turns,
        Version: page.Version,
        Settings: page.Settings.Mark,
      },
      [`${page.Path}/live`]: { turn: "t2", items: [], steps: 0, skip: 0 },
    }
  )
}

const told: ReplyFrame = {
  v: 1,
  type: "reply",
  room: "a",
  thread: page.Thread.ID,
  turn: "t2",
  steps: 1,
  what: "Read",
  detail: "brief.md",
  timeline: {
    from: 0,
    items: [
      { kind: "said", text: "Looking first." },
      { kind: "step", what: "Read", detail: "brief.md" },
      { kind: "said", text: "Now writing" },
    ],
    count: 3,
    skip: 0,
  },
}

describe("a reply being written in a conversation with one agent", () => {
  it("is drawn as the socket tells it, and the page stops asking for it", async () => {
    const { asked } = draw()
    const reply = await screen.findByTestId("reply")
    await vi.waitFor(() => expect(opened).toHaveLength(1))
    act(() => {
      opened[0].events.onFollowing(true as never)
      opened[0].events.onReply(told as never)
    })
    expect(await within(reply).findByText("Now writing")).toBeTruthy()
    expect(within(reply).getByRole("status").textContent).toBe("Read")
    const asking = () => asked.filter((path) => path.endsWith("/live")).length
    const before = asking()
    await new Promise((done) => setTimeout(done, 1_700))
    expect(asking()).toBe(before)
  })

  it("is asked for every moment while the socket is down", async () => {
    const { asked } = draw()
    await screen.findByTestId("reply")
    await vi.waitFor(
      () =>
        expect(
          asked.filter((path) => path.endsWith("/live")).length
        ).toBeGreaterThan(1),
      { timeout: 4_000 }
    )
  })
})
