import { fireEvent, screen, waitFor } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

const page = {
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
    Name: "turn.patch",
    Raw: "/jobs/t1/files/turn.patch",
    Whole: "1 KB",
    Shown: "1 KB",
    Empty: false,
    Files: [
      {
        Name: "secret.go",
        Meta: null,
        Binary: false,
        Deleted: false,
        Added: 1,
        Removed: 0,
        Hunks: [
          {
            Header: "@@ -0,0 +1 @@",
            Lines: [{ Kind: "added", Old: 0, New: 1, Text: "var token = 1" }],
          },
        ],
      },
    ],
  },
} as ChangesData

describe("review 84: changes the person may no longer read", () => {
  it("are not kept on the page when the read again says the person may not see them", async () => {
    const data: Record<string, unknown> = { [href]: page }
    const { asked } = renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      data
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on secret.go added line 1",
      })
    )
    // The person was taken out of the room: the turn's changes now answer 404, as the page does for a room they left.
    delete data[href]
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return before(path, init)
        const answer = new Response("", { status: 200 })
        Object.defineProperty(answer, "url", {
          value: new URL("/instances/p1/threads/1#t2", location.origin).href,
        })
        return answer
      })
    )
    fireEvent.change(
      screen.getByRole("textbox", {
        name: "Tell Ada about secret.go added line 1",
      }),
      { target: { value: "hi" } }
    )
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    // The page was read again, and answered 404.
    await waitFor(() =>
      expect(
        asked.filter((each) => each.endsWith(href)).length
      ).toBeGreaterThan(1)
    )
    await waitFor(
      () => expect(screen.queryByText("var token = 1")).toBeNull(),
      {
        timeout: 3000,
      }
    )
  }, 30000)
})
