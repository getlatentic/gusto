import { fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

const drawnFiles = vi.hoisted(() => ({ count: 0 }))
vi.mock("@/pages/work/patch-file", async (importOriginal) => {
  const real = await importOriginal<typeof import("@/pages/work/patch-file")>()
  return {
    ...real,
    PatchFile: (props: Parameters<typeof real.PatchFile>[0]) => {
      drawnFiles.count++
      return real.PatchFile(props)
    },
  }
})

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

describe("typing a comment", () => {
  // The line's comment button opens and closes a box under the line: a disclosure. A screen reader user is told nothing of
  // whether it is open.
  it("says on the line's button whether its comment box is open", async () => {
    draw()
    const button = await screen.findByRole("button", {
      name: "Comment on hello.go added line 2",
    })
    expect(button.getAttribute("aria-expanded")).toBe("false")
    fireEvent.click(button)
    expect(button.getAttribute("aria-expanded")).toBe("true")
  })

  // Each key typed in a comment box sets the draft held above every file, so the whole diff, every file and every line of it, is
  // drawn again on each keystroke: a turn's changes can be some hundred thousand lines.
  it("does not draw every file again for each key typed in a comment", async () => {
    const file = changes.Patch!.Files![0]
    draw({
      ...changes,
      Files: 3,
      Patch: {
        ...changes.Patch!,
        Files: [file, { ...file, Name: "a.go" }, { ...file, Name: "b.go" }],
      },
    })
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    const before = drawnFiles.count
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "w" } })
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "wh" } })
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "why" } })
    // At most the file whose box is open is drawn again; the other two are not touched.
    expect(drawnFiles.count - before).toBeLessThanOrEqual(3)
  })

  // Escape while an input method is composing cancels the composition, as the chat's composer knows; here it also throws the box
  // away, with the person's place in it.
  it("keeps the box open when Escape only ends an input method's composition", async () => {
    draw()
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "なぜ" } })
    fireEvent.keyDown(screen.getByRole("textbox"), {
      key: "Escape",
      isComposing: true,
    })
    expect(screen.queryByRole("textbox")).not.toBeNull()
  })
})
