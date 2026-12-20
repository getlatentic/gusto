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

it("drops a removed message from the list after an earlier note", async () => {
  const both = conversationOf((p) => {
    p.Waiting = true
    p.Latest = "t1"
    p.Queued = [
      { ID: "m1", Said: "first waiting", Queued: 1, Mine: true },
      { ID: "m2", Said: "second waiting", Queued: 2, Mine: true },
    ]
  })
  const note =
    "that message is no longer waiting, so it can no longer be changed"
  const refusedAt = `${both.Path}?refused=${encodeURIComponent(note)}`
  const data: Record<string, unknown> = {
    [both.Path]: both,
    [refusedAt]: { ...both, Unsent: note },
    [`${both.Path}/live`]: { turn: "t1", items: [], steps: 0 },
  }
  const { asked } = renderPage(
    both.Path,
    "/instances/:id/threads/:thread",
    <ConversationPage />,
    data
  )
  await screen.findByText("second waiting")
  const read = globalThis.fetch as (path: string) => Promise<Response>
  let posts = 0
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "POST") {
        posts++
        const answer = new Response("", { status: 200 })
        const url = posts === 1 ? refusedAt : both.Path
        if (posts === 2) {
          data[both.Path] = { ...both, Queued: [both.Queued![0]] }
          data[refusedAt] = { ...both, Unsent: note, Queued: [both.Queued![0]] }
        }
        Object.defineProperty(answer, "url", {
          value: `${location.origin}${url}`,
        })
        return answer
      }
      asked.push(path)
      return read(path)
    })
  )
  fireEvent.click(screen.getAllByRole("button", { name: /Send now/ })[0])
  expect((await screen.findByRole("alert")).textContent).toBe(note)
  fireEvent.click(screen.getAllByRole("button", { name: "Remove" })[1])
  await waitFor(() => expect(posts).toBe(2))
  await new Promise((r) => setTimeout(r, 300))
  expect(screen.queryByText("second waiting")).toBeNull()
})
