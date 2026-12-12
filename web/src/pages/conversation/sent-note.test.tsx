import { fireEvent, screen, waitFor } from "@testing-library/react"
import { beforeEach, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf } from "@/pages/conversation/fixture"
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

it("drops a note once the next message is sent without one", async () => {
  const note =
    "the reply you saw is no longer being written, so nothing was stopped; your message is next in this conversation"
  const page = conversationOf((p) => {
    p.Waiting = true
    p.Latest = "t2"
    p.Unsent = note
  })
  const at = `${page.Path}?refused=${encodeURIComponent(note)}`
  const { asked } = renderPage(
    at,
    "/instances/:id/threads/:thread",
    <ConversationPage />,
    {
      [at]: page,
      [`${page.Path}`]: { ...page, Unsent: "" },
      [`${page.Path}/live`]: { turn: "t2", items: [], steps: 0 },
    }
  )
  expect((await screen.findByRole("alert")).textContent).toBe(note)
  const data = globalThis.fetch as (path: string) => Promise<Response>
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "POST") {
        const answer = new Response("", { status: 200 })
        Object.defineProperty(answer, "url", {
          value: `${location.origin}${page.Path}#t9`,
        })
        return answer
      }
      asked.push(path)
      return data(path)
    })
  )
  const box = await screen.findByTestId("message-box")
  fireEvent.change(box, { target: { value: "and keep it short" } })
  fireEvent.click(screen.getByRole("button", { name: "Steer" }))
  await waitFor(() => expect((box as HTMLTextAreaElement).value).toBe(""))
  await new Promise((r) => setTimeout(r, 100))
  expect(screen.queryByRole("alert")?.textContent ?? "").not.toBe(note)
})
