import { act, screen, within } from "@testing-library/react"
import { useEffect, useState } from "react"
import { describe, expect, it } from "vitest"

import { conversationOf } from "@/pages/conversation/fixture"
import { QueuedMessages } from "@/pages/conversation/queued-messages"
import type { ConversationData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const route = "/instances/:id/threads/:thread"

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
  return (
    <>
      <QueuedMessages page={page} />
      <textarea data-testid="message-box" aria-label="Message" />
    </>
  )
}

describe("review 68: the last queued message is taken back by keyboard", () => {
  // The list unmounts with its last row, and with it the hook that would give focus back, so focus falls to the page body: a
  // keyboard or screen-reader person loses their place and the next Tab starts from the top of the page.
  it("does not leave focus on the page body", () => {
    const start = conversationOf((page) => {
      page.Waiting = true
      page.Latest = "t2"
      page.Queued = [{ ID: "t3", Said: "one", Queued: 1, Mine: true }]
    })
    renderPage(start.Path, route, <Harness start={start} />, {})
    const list = screen.getByRole("list", {
      name: "Messages waiting for the reply to end",
    })
    within(list).getByRole("button", { name: "Remove" }).focus()
    act(() => replace([]))
    expect(screen.queryByTestId("queued")).toBeNull()
    expect(document.activeElement).toBe(screen.getByTestId("message-box"))
  })
})
