import { fireEvent, screen, within } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { taskOf } from "@/pages/work/fixture"
import { TaskPage } from "@/pages/work/task-page"
import { renderPage } from "@/test/render"

describe("review 51: the proof's list of files", () => {
  // The manifest names 3 files, one is gone, so the record does not check out and the list holds 2. The cut note is written for a
  // list that is cut at 1000 ("the record holds them all"); here it tells a person the record holds a file it does not hold.
  it("does not say the record holds every file when a file the manifest names is gone", async () => {
    const base = taskOf()
    renderPage("/jobs/t1", "/jobs/:id", <TaskPage />, {
      "/jobs/t1": {
        ...base,
        Files: [
          { Name: "a.txt", SHA256: "aa" },
          { Name: "b.txt", SHA256: "bb" },
        ],
        Proof: {
          ...base.Proof!,
          Holds: false,
          Files: 3,
          Wrong: ["c.txt is missing"],
        },
      },
    })
    const proof = await screen.findByTestId("task-proof")
    fireEvent.click(
      within(proof).getByRole("button", {
        name: /Each file and its fingerprint/,
      })
    )
    expect(proof.textContent).not.toContain("the record holds them all")
  })
})
