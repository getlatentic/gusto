import { act, fireEvent, screen } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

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

// heldPosts makes each POST wait until the test answers it.
function heldPosts() {
  const before = globalThis.fetch
  const answers: ((landed: string) => void)[] = []
  vi.stubGlobal(
    "fetch",
    vi.fn((path: string, init?: RequestInit) => {
      if (init?.method !== "POST") return before(path, init)
      return new Promise<Response>((resolve) => {
        answers.push((landed) => {
          const response = new Response("", { status: 200 })
          Object.defineProperty(response, "url", {
            value: new URL(landed, location.origin).href,
          })
          resolve(response)
        })
      })
    })
  )
  return answers
}

describe("the message box while a message is on its way", () => {
  it("keeps what the person types after pressing Send, as a comment's draft does", async () => {
    const page = conversationOf()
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
    const box = (await screen.findByTestId(
      "message-box"
    )) as HTMLTextAreaElement
    const answers = heldPosts()
    fireEvent.change(box, { target: { value: "first thought" } })
    fireEvent.submit(box.closest("form")!)
    expect(answers).toHaveLength(1)
    // The person goes on typing while the first message is sent.
    fireEvent.change(box, {
      target: { value: "first thought and a second one" },
    })
    await act(async () => answers[0](`${page.Path}#t9`))
    expect(box.value).toBe("and a second one")
  })
})
