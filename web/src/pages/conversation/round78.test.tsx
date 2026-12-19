import { act, fireEvent, screen, within } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { roomOf } from "@/pages/conversation/fixture"
import type { ConversationData } from "@/pages/conversation/types"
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

const route = "/instances/:id/threads/:thread"

function drawRoom(page: ConversationData, query: string) {
  const at = `${page.Path}${query}`
  return renderPage(at, route, <ConversationPage />, {
    [at]: page,
    [`${page.Path}/turns`]: {
      Turns: page.Turns,
      Version: page.Version,
      Settings: page.Settings.Mark,
    },
  })
}

describe("review 78: the room's forms", () => {
  it("sends the Add dialog once when it is pressed twice while the first is on its way", async () => {
    const page = roomOf((now) => {
      now.Members = { ...now.Members!, Addable: [] }
    })
    drawRoom(page, "?add=1")
    const reads = globalThis.fetch as unknown as (
      ...args: unknown[]
    ) => Promise<Response>
    const posts: string[] = []
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          posts.push(path)
          return new Promise<Response>(() => {})
        }
        return reads(path, init)
      })
    )
    const dialog = await screen.findByTestId("add-dialog")
    const form = dialog.querySelector("form")!
    await act(async () => {
      fireEvent.submit(form)
    })
    await act(async () => {
      fireEvent.submit(form)
    })
    expect(within(dialog).queryAllByRole("button").length).toBeGreaterThan(0)
    expect(posts).toHaveLength(1)
  })
})
