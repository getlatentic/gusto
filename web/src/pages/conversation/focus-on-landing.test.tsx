import { act, fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

const changes: ChangesData = {
  Turn: "t1",
  Said: "add a greeting",
  Conversation: "/instances/p1/threads/1",
  Room: false,
  Agent: "Ada",
  Unasked: "",
  Done: true,
  Split: false,
  Own: false,
  LeftOut: [],
  LeftOutCount: 0,
  AlsoBrought: [],
  AlsoBroughtCount: 0,
  Unstaged: [],
  UnstagedCount: 0,
  UnstagedAll: false,
  Files: 1,
  Patch: {
    Cut: false,
    Name: "diff.patch",
    Raw: "/jobs/t1/files/diff.patch",
    Whole: "1 KB",
    Shown: "1 KB",
    Empty: false,
    Files: [
      {
        Name: "hello.go",
        Meta: null,
        Binary: false,
        Deleted: false,
        Added: 1,
        Removed: 0,
        Hunks: [
          {
            Header: "@@ -1 +1,2 @@",
            Lines: [
              { Kind: "context", Old: 1, New: 1, Text: "package main" },
              { Kind: "added", Old: 0, New: 2, Text: "var s = 1" },
            ],
          },
        ],
      },
    ],
  },
}

// heldPosts makes each POST wait until the test answers it, and counts them.
function heldPosts() {
  const before = globalThis.fetch
  const answers: ((landed: string) => void)[] = []
  const fetcher = vi.fn((path: string, init?: RequestInit) => {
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
  vi.stubGlobal("fetch", fetcher)
  const posts = () =>
    fetcher.mock.calls.filter(([, init]) => init?.method === "POST").length
  return { answers, posts }
}

function draw() {
  renderPage(
    "/instances/p1/threads/1",
    "/instances/:id/threads/:thread",
    <TurnChanges href={href} onSent={vi.fn()} />,
    { [href]: changes }
  )
}

const openLine = async (name: string) =>
  fireEvent.click(await screen.findByRole("button", { name }))

describe("a comment landing", () => {
  // The person sends, keeps typing a follow-up in the same box while the comment is on its way, and the server takes it. The box
  // stays open with the follow-up, so focus must stay in it: moving it to "Sent" sends the next keystrokes nowhere.
  it("leaves focus in the box being typed in when a comment lands", async () => {
    draw()
    await openLine("Comment on hello.go added line 2")
    const { answers } = heldPosts()
    const box = screen.getByRole("textbox") as HTMLTextAreaElement
    fireEvent.change(box, { target: { value: "why 1?" } })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    box.focus()
    fireEvent.change(box, { target: { value: "why 1? and also" } })
    await act(async () => {
      answers[0]("/instances/p1/threads/1#t2")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    const still = screen.getByRole("textbox") as HTMLTextAreaElement
    expect(still.value).toBe("and also")
    expect(document.activeElement).toBe(still)
  })
})
