import { fireEvent, screen } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

function changes(): ChangesData {
  return {
    Turn: "t1",
    Said: "rename a variable",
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
          Removed: 1,
          Hunks: [
            {
              Header: "@@ -1,2 +1,2 @@",
              Lines: [
                { Kind: "context", Old: 1, New: 1, Text: "package main" },
                { Kind: "removed", Old: 2, New: 0, Text: 'var s = "hi"' },
                { Kind: "added", Old: 0, New: 2, Text: 'var s = "hello"' },
              ],
            },
          ],
        },
      ],
    },
  }
}

async function draw() {
  renderPage(
    "/instances/p1/threads/1",
    "/instances/:id/threads/:thread",
    <TurnChanges href={href} onSent={() => {}} />,
    { [href]: changes() }
  )
  await screen.findByTestId("turn-changes")
}

describe("the changes page", () => {
  // Removed line 2 and added line 2 are different lines: the box must say which one the person is writing about, as the button did.
  it("names a removed line as removed in the comment box's label", async () => {
    await draw()
    fireEvent.click(
      screen.getByRole("button", { name: "Comment on hello.go removed line 2" })
    )
    expect(screen.getByRole("textbox", { name: /removed line 2/ })).toBeTruthy()
  })

  // Opening another line's box drops what the person wrote in the first, with no word of it.
  it("keeps what the person wrote when they open another line's box", async () => {
    await draw()
    fireEvent.click(
      screen.getByRole("button", { name: "Comment on hello.go removed line 2" })
    )
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why drop hi?" },
    })
    fireEvent.click(
      screen.getByRole("button", { name: "Comment on hello.go added line 2" })
    )
    expect((screen.getByRole("textbox") as HTMLTextAreaElement).value).toBe(
      "why drop hi?"
    )
  })
})
