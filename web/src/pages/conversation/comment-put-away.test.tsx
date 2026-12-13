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

describe("a comment sent and then put away", () => {
  // The person sends a comment and, while it is on its way, presses Escape (or Cancel, or opens another line). The box closes as
  // it does when a comment is sent. The server refuses the comment, but the refusal is set on the box that is gone, so nothing
  // on the page says the comment was not sent, and nothing says it was: the person is left to believe it reached the agent.
  it("still says the server refused it", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: changes }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    const before = globalThis.fetch
    let answer: (landed: string) => void = () => {}
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return before(path, init)
        return new Promise<Response>((resolve) => {
          answer = (landed) => {
            const response = new Response("", { status: 200 })
            Object.defineProperty(response, "url", {
              value: new URL(landed, location.origin).href,
            })
            resolve(response)
          }
        })
      })
    )
    const box = screen.getByRole("textbox")
    fireEvent.change(box, { target: { value: "why 1?" } })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.keyDown(screen.getByRole("textbox"), { key: "Escape" })
    expect(screen.queryByRole("textbox")).toBeNull()
    await act(async () => {
      answer("/instances/p1/threads/1?refused=the+room+is+archived")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(screen.queryByText(/the room is archived/)).not.toBeNull()
  })
})
