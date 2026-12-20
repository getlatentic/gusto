import { fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

const own: ChangesData = {
  Turn: "t1",
  Said: "add a greeting",
  Conversation: "/instances/p1/threads/1",
  Room: false,
  Agent: "Ada",
  Unasked: "",
  Done: true,
  Split: true,
  Own: true,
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
    Name: "turn.patch",
    Raw: "/jobs/t1/files/turn.patch",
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

describe("a view that cannot be read", () => {
  // The person presses "Show everything that changed" with the keyboard and the read of everything fails. The button they
  // pressed is replaced by the failure and its way back, and focus falls to the page's body: a keyboard or screen reader user
  // is left nowhere, and must tab from the top of the page to find the way back.
  it("keeps focus on the switch when the view switched to cannot be read", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: own }
    )
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) =>
        path.includes("whole=1")
          ? Promise.resolve(new Response("busy", { status: 503 }))
          : before(path, init)
      )
    )
    const toggle = await screen.findByRole("button", {
      name: "Show everything that changed",
    })
    toggle.focus()
    fireEvent.click(toggle)
    const back = await screen.findByRole(
      "button",
      { name: "Show only this reply's changes" },
      { timeout: 8000 }
    )
    expect(document.activeElement).toBe(back)
  }, 15000)
})
