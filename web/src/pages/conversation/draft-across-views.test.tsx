import { fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

function changesOf(over: Partial<ChangesData>): ChangesData {
  return {
    Turn: "t1",
    Said: "pull and fix",
    Conversation: "/instances/p1/threads/1",
    Room: false,
    Agent: "Ada",
    Unasked: "",
    Done: true,
    Split: true,
    Own: true,
    LeftOut: ["pulled.txt"],
    LeftOutCount: 1,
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
    ...over,
  }
}

describe("a comment draft", () => {
  // The person writes a comment, looks at everything that changed to check the line against the pull, and comes back: what they
  // wrote is gone with no word of it, though the box keeps a draft across lines and across closing.
  it("keeps a comment's draft across the switch to everything and back", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      {
        [href]: changesOf({}),
        [`${href}?whole=1`]: changesOf({ Own: false, Files: 2 }),
      }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "is this from the pull?" },
    })
    fireEvent.click(
      screen.getByRole("button", { name: "Show everything that changed" })
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Show only this reply's changes",
      })
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    expect((screen.getByRole("textbox") as HTMLTextAreaElement).value).toBe(
      "is this from the pull?"
    )
  })
})
