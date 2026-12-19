import { render, screen } from "@testing-library/react"
import { MemoryRouter } from "react-router"
import { describe, expect, it } from "vitest"

import { ChangesLink } from "@/pages/conversation/changes-link"
import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import type { DiffFile } from "@/pages/work/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

function fileOf(name: string): DiffFile {
  return {
    Name: name,
    Meta: null,
    Binary: false,
    Deleted: false,
    Added: 1,
    Removed: 0,
    Hunks: [
      {
        Header: "@@ -0,0 +1 @@",
        Lines: [{ Kind: "added", Old: 0, New: 1, Text: "x" }],
      },
    ],
  }
}

function changesOf(files: DiffFile[]): ChangesData {
  return {
    Turn: "t1",
    Said: "add two files",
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
    Files: files.length,
    Patch: {
      Cut: false,
      Name: "diff.patch",
      Raw: "/jobs/t1/files/diff.patch",
      Whole: "1 KB",
      Shown: "1 KB",
      Empty: false,
      Files: files,
    },
  }
}

describe("the changes, read aloud,", () => {
  // The link's parts are read as one run of text: "−0" and "1 more file" must not run together as "−01 more file".
  it("the changes link reads its counts apart", () => {
    render(
      <MemoryRouter>
        <ChangesLink
          changes={{
            Href: href,
            Files: 0,
            Added: 0,
            Removed: 0,
            LeftOut: 1,
            AlsoBrought: 0,
            Unrecorded: 0,
            UnrecordedAll: false,
          }}
          said="pull"
          onOpen={() => false}
        />
      </MemoryRouter>
    )
    expect(screen.queryByRole("link", { name: /−01 more/ })).toBeNull()
  })

  // Line 1 of two files is two different lines: a screen reader listing the buttons must be able to tell them apart.
  it("names the file in each line's comment button", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={() => {}} />,
      { [href]: changesOf([fileOf("a.go"), fileOf("b.go")]) }
    )
    await screen.findByTestId("turn-changes")
    const names = screen
      .getAllByRole("button", { name: /^Comment on/ })
      .map((each) => each.getAttribute("aria-label"))
    expect(new Set(names).size).toBe(names.length)
  })
})
