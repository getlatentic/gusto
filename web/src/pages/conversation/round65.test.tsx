import { fireEvent, screen, within } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf } from "@/pages/conversation/fixture"
import type { ConversationData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const route = "/instances/:id/threads/:thread"

function draw(page: ConversationData) {
  return renderPage(page.Path, route, <ConversationPage />, {
    [page.Path]: page,
    [`${page.Path}/turns`]: {
      Turns: page.Turns,
      Version: page.Version,
      Settings: page.Settings.Mark,
    },
  })
}

const waiting = () =>
  conversationOf((page) => {
    page.Waiting = true
    page.Latest = "t2"
    page.Queued = [{ ID: "t3", Said: "then the tests", Queued: 1, Mine: true }]
  })

describe("review 65: the queued message being changed", () => {
  // Change moves focus into the field; Escape closes the field and the Change button comes back, but focus is left on the page
  // body, so a keyboard or screen-reader person starts again from the top of the page.
  it("puts focus back on Change when Escape leaves the field", async () => {
    draw(waiting())
    const queued = await screen.findByRole("list", {
      name: "Messages waiting for the reply to end",
    })
    fireEvent.click(within(queued).getByRole("button", { name: "Change" }))
    const field = within(queued).getByRole("textbox", {
      name: "Change the queued message",
    })
    expect(document.activeElement).toBe(field)
    fireEvent.keyDown(field, { key: "Escape" })
    expect(document.activeElement).toBe(
      within(queued).getByRole("button", { name: "Change" })
    )
  })
})
