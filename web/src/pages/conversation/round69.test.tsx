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
      <input aria-label="Elsewhere" />
    </>
  )
}

const start = () =>
  conversationOf((page) => {
    page.Waiting = true
    page.Latest = "t2"
    page.Queued = [{ ID: "t3", Said: "one", Queued: 1, Mine: true }]
  })

describe("review 69: focus after the queue empties", () => {
  it("does not pull focus to the message box when the person had left the list for the page body", () => {
    const first = start()
    renderPage(first.Path, route, <Harness start={first} />, {})
    const list = screen.getByRole("list", {
      name: "Messages waiting for the reply to end",
    })
    within(list).getByRole("button", { name: "Remove" }).focus()
    ;(document.activeElement as HTMLElement).blur()
    expect(document.activeElement).toBe(document.body)
    act(() => replace([]))
    expect(document.activeElement).toBe(document.body)
  })
  it("leaves focus in another field when the list empties", () => {
    const first = start()
    renderPage(first.Path, route, <Harness start={first} />, {})
    const list = screen.getByRole("list", {
      name: "Messages waiting for the reply to end",
    })
    within(list).getByRole("button", { name: "Remove" }).focus()
    screen.getByLabelText("Elsewhere").focus()
    act(() => replace([]))
    expect(document.activeElement).toBe(screen.getByLabelText("Elsewhere"))
  })
})
