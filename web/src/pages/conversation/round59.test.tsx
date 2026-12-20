import { fireEvent, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { attach } from "@/domain/live-room"
import {
  ConversationContext,
  type Conversation,
} from "@/pages/conversation/conversation-context"
import { RoomMenu } from "@/pages/conversation/room-menu"
import { MessageTools } from "@/pages/conversation/message-tools"
import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, roomOf } from "@/pages/conversation/fixture"
import { renderPage } from "@/test/render"

beforeEach(() => {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
})
afterEach(() => vi.unstubAllGlobals())

describe("review 59: a note on a message that was taken", () => {
  // The server queues a steered message and then tells the person, in the same `refused` address field, that the reply it
  // meant to stop was already over (internal/web/conversation.go say -> steer -> turnAway). The message is queued; the box says
  // it was not sent and keeps the words, so sending again queues the message twice.
  it("clears the box and does not say 'not sent' when the server queued the message and added a note", async () => {
    const page = conversationOf((each) => {
      each.Waiting = true
      each.Latest = "t2"
    })
    const note =
      "the reply you saw is no longer being written, so nothing was stopped; your message is next in this conversation"
    renderPage(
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
      }
    )
    const wrapped = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          const answer = new Response("", { status: 200 })
          Object.defineProperty(answer, "url", {
            value: new URL(
              `${page.Path}?refused=${encodeURIComponent(note)}&refused-seal=x&queued=1`,
              location.origin
            ).href,
          })
          return answer
        }
        return wrapped(path, init)
      })
    )
    const box = (await screen.findByTestId(
      "message-box"
    )) as HTMLTextAreaElement
    fireEvent.change(box, { target: { value: "and keep it short" } })
    fireEvent.submit(box.closest("form")!)
    await vi.waitFor(() => expect(box.value).toBe(""))
    expect(document.body.textContent).not.toMatch(/was not sent/)
  })
})

describe("review 59: counts in words", () => {
  it("says a message takes at most 1 file, not 1 files", () => {
    const file = (name: string) => new File(["x"], name)
    const { refused } = attach([], [file("a"), file("b")], 1, 1000)
    expect(refused).not.toMatch(/\b1 files\b/)
  })
})

describe("review 59: copying a message", () => {
  // MessageTools says "Copied" whether or not the browser took the words: with no clipboard (a server on plain http) or a refused
  // write, the label says Copied and nothing was copied. The proof's Copy button says it only after the write.
  it("does not say Copied when the browser has no clipboard", async () => {
    Object.defineProperty(navigator, "clipboard", {
      value: undefined,
      configurable: true,
    })
    const held = { answer: () => {} } as unknown as Conversation
    render(
      <ConversationContext.Provider value={held}>
        <MessageTools copy={() => "hello"} />
      </ConversationContext.Provider>
    )
    await userEvent.click(screen.getByRole("button", { name: "Copy" }))
    expect(screen.queryByRole("button", { name: "Copied" })).toBeNull()
  })

  it("does not say Copied when the browser refuses the write", async () => {
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText: () => Promise.reject(new Error("denied")) },
      configurable: true,
    })
    const held = { answer: () => {} } as unknown as Conversation
    render(
      <ConversationContext.Provider value={held}>
        <MessageTools copy={() => "hello"} />
      </ConversationContext.Provider>
    )
    await userEvent.click(screen.getByRole("button", { name: "Copy" }))
    await new Promise((resolve) => setTimeout(resolve, 20))
    expect(screen.queryByRole("button", { name: "Copied" })).toBeNull()
  })
})

describe("review 59: copying a room's link", () => {
  it("does not say Link copied when the browser has no clipboard", async () => {
    Object.defineProperty(navigator, "clipboard", {
      value: undefined,
      configurable: true,
    })
    const held = {
      page: roomOf(),
      post: async () => true,
    } as unknown as Conversation
    render(
      <ConversationContext.Provider value={held}>
        <RoomMenu onDialog={() => {}} />
      </ConversationContext.Provider>
    )
    await userEvent.click(screen.getByTestId("room-menu"))
    await userEvent.click(await screen.findByText("Copy link"))
    expect(screen.queryByText("Link copied")).toBeNull()
  })
})
