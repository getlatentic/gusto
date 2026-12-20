import { act, screen, within } from "@testing-library/react"
import { useEffect, useState } from "react"
import { describe, expect, it } from "vitest"

import { conversationOf } from "@/pages/conversation/fixture"
import { QueuedMessages } from "@/pages/conversation/queued-messages"
import type { ConversationData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const route = "/instances/:id/threads/:thread"

const three = () =>
  conversationOf((page) => {
    page.Waiting = true
    page.Latest = "t2"
    page.Queued = [
      { ID: "t3", Said: "one", Queued: 1, Mine: true },
      { ID: "t4", Said: "two", Queued: 2, Mine: true },
      { ID: "t5", Said: "three", Queued: 3, Mine: true },
    ]
  })

// Harness holds the page as the poll would replace it, and lets the test replace it.
let replace: (ids: string[]) => void = () => {}
function Harness({ start }: { start: ConversationData }) {
  const [page, setPage] = useState(start)
  useEffect(() => {
    replace = (ids) =>
      setPage((now) => ({
        ...now,
        Queued: start.Queued!.filter((message) => ids.includes(message.ID)),
      }))
  }, [start])
  return <QueuedMessages page={page} />
}

function drawn() {
  const start = three()
  renderPage(start.Path, route, <Harness start={start} />, {})
  return screen.getByRole("list", {
    name: "Messages waiting for the reply to end",
  })
}

describe("review 67: focus in the queued list", () => {
  // Focus is noted by the row's index when it enters the list. When a row above the focused one is taken back (by someone else,
  // seen on the next poll) the focused row keeps its button but has a new index, so the note is stale: taking back the row that
  // holds focus then does not give focus back to a neighbour, and it falls to the page body.
  it("keeps focus in the list after a row above the focused row left earlier", () => {
    const list = drawn()
    within(list).getAllByRole("button", { name: "Remove" })[1].focus()
    act(() => replace(["t4", "t5"]))
    expect(document.activeElement).toBe(
      within(list).getAllByRole("button", { name: "Remove" })[0]
    )
    act(() => replace(["t5"]))
    expect(document.activeElement).not.toBe(document.body)
  })

  // Focus leaves the list to the page body (a click on empty space) without a focusin to say so, so the note still names the row;
  // when that row is taken back the person is pulled back into the list.
  it("does not pull focus back into the list from the page body", () => {
    const list = drawn()
    const button = within(list).getAllByRole("button", { name: "Remove" })[0]
    button.focus()
    button.blur()
    expect(document.activeElement).toBe(document.body)
    act(() => replace(["t4", "t5"]))
    expect(document.activeElement).toBe(document.body)
  })
})
