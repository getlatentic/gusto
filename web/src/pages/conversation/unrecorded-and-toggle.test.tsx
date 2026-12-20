import { fireEvent, screen } from "@testing-library/react"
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

function draw(data: ChangesData = changes) {
  renderPage(
    "/instances/p1/threads/1",
    "/instances/:id/threads/:thread",
    <TurnChanges href={href} onSent={vi.fn()} />,
    { [href]: data }
  )
}

describe("unrecorded turns and the line button", () => {
  // The line's button says aria-expanded, so it is announced as a disclosure that opens and closes the box under the line. Pressed
  // again while the box is open, it leaves the box open and still says "expanded": the control a screen reader user was told
  // toggles the box cannot close it.
  it("closes the line's box when its expanded button is pressed again", async () => {
    draw()
    const button = await screen.findByRole("button", {
      name: "Comment on hello.go added line 2",
    })
    fireEvent.click(button)
    expect(button.getAttribute("aria-expanded")).toBe("true")
    fireEvent.click(button)
    expect(button.getAttribute("aria-expanded")).toBe("false")
    expect(screen.queryByRole("textbox")).toBeNull()
  })

  // When git could not record the folder at all, the runner keeps an empty patch and says so. The page then says both that the
  // reply changed no files and that nothing of the folder was recorded: the first is a claim the record cannot make.
  it("does not say the reply changed no files when nothing was recorded", async () => {
    draw({
      ...changes,
      Files: 0,
      Unstaged: ["pipe"],
      UnstagedCount: 1,
      UnstagedAll: true,
      Patch: { ...changes.Patch!, Empty: true, Files: [] },
    })
    expect(
      await screen.findByText(/Git could not record the folder at all/)
    ).toBeTruthy()
    expect(screen.queryByText(/This reply changed no files/)).toBeNull()
  })
})
