import { screen, within } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import type { DiffFile } from "@/pages/work/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

const file: DiffFile = {
  Name: "a.go",
  Meta: null,
  Binary: false,
  Deleted: false,
  Added: 1,
  Removed: 1,
  Hunks: [
    {
      Header: "@@ -1,2 +1,2 @@",
      Lines: [
        { Kind: "context", Old: 1, New: 1, Text: "keep()" },
        { Kind: "removed", Old: 2, New: 0, Text: "check(user)" },
        { Kind: "added", Old: 0, New: 2, Text: "skip(user)" },
      ],
    },
  ],
}

const page: ChangesData = {
  Turn: "t1",
  Said: "drop the check",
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
    Files: [file],
  },
}

describe("the diff, read without colour,", () => {
  // An added line and an unchanged line differ only by their background colour: the text column drops git's "+", no cell says
  // "added", and the comment button reads "Comment on a.go line 2" for the added line as it would for an unchanged one. A screen
  // reader, or a person who cannot tell the green from the plain, cannot tell what the agent added from what it left alone.
  it("says which lines were added", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={() => {}} />,
      { [href]: page }
    )
    await screen.findByTestId("turn-changes")
    const added = screen.getByText("skip(user)").closest("tr")!
    expect(added.textContent).toMatch(/\+|added/)
    expect(
      within(added).getByRole("button").getAttribute("aria-label")
    ).toMatch(/added/)
  })
})
