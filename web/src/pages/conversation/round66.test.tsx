import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf } from "@/pages/conversation/fixture"
import type { ConversationData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const route = "/instances/:id/threads/:thread"

const waiting = () =>
  conversationOf((page) => {
    page.Waiting = true
    page.Latest = "t2"
    page.Queued = [
      { ID: "t3", Said: "then the tests", Queued: 1, Mine: true },
      { ID: "t4", Said: "then the docs", Queued: 2, Mine: true },
    ]
  })

describe("review 66: a queued message taken back", () => {
  // Remove unmounts the row that holds the button pressed, so focus falls to the page body and a keyboard or screen-reader
  // person starts again from the top of the page. Change gets its focus back (round 65); Remove and Send now do not.
  it("keeps focus inside the list when a message is removed", async () => {
    const page = waiting()
    const data: Record<string, unknown> = {}
    const put = (shown: ConversationData) => {
      data[shown.Path] = shown
      data[`${shown.Path}/turns`] = {
        Turns: shown.Turns,
        Version: shown.Version,
        Settings: shown.Settings.Mark,
      }
    }
    put(page)
    renderPage(page.Path, route, <ConversationPage />, data)
    const queued = await screen.findByRole("list", {
      name: "Messages waiting for the reply to end",
    })
    const real = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          put({ ...page, Queued: page.Queued!.slice(1) })
          return new Response("", { status: 200 })
        }
        return real(path, init)
      })
    )
    const first = within(queued).getAllByRole("button", { name: "Remove" })[0]
    first.focus()
    fireEvent.click(first)
    await waitFor(() =>
      expect(within(queued).getAllByRole("listitem")).toHaveLength(1)
    )
    expect(document.activeElement).not.toBe(document.body)
  })
})
