import { render, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TaskPatch } from "@/pages/work/task-patch"
import { taskOf } from "@/pages/work/fixture"
import type { DiffFile } from "@/pages/work/types"

const section = (kind: "removed" | "added", text: string): DiffFile => ({
  Name: "run.sh",
  Meta: null,
  Binary: false,
  Deleted: kind === "removed",
  Added: kind === "added" ? 1 : 0,
  Removed: kind === "removed" ? 1 : 0,
  Hunks: [
    {
      Header: kind === "removed" ? "@@ -1 +0,0 @@" : "@@ -0,0 +1 @@",
      Lines: [
        kind === "removed"
          ? { Kind: "removed", Old: 1, New: 0, Text: text }
          : { Kind: "added", Old: 0, New: 1, Text: text },
      ],
    },
  ],
})

describe("the task page's patch", () => {
  it("a path git lists twice (a link that became a file) is drawn once per section with no duplicate React keys", () => {
    const errors = vi.spyOn(console, "error").mockImplementation(() => {})
    const page = taskOf({
      Patch: {
        Cut: false,
        Name: "diff.patch",
        Raw: "/jobs/t1/files/diff.patch",
        Whole: "1 KB",
        Shown: "1 KB",
        Empty: false,
        Files: [section("removed", "target"), section("added", "echo hi")],
      },
    })
    render(<TaskPatch page={page} />)
    expect(screen.getAllByTestId("patch-file")).toHaveLength(2)
    const keyWarnings = errors.mock.calls.filter((call) =>
      String(call[0]).includes("same key")
    )
    errors.mockRestore()
    expect(keyWarnings).toHaveLength(0)
  })
})
