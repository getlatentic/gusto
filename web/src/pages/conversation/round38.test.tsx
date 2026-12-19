import { fireEvent, render, screen, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { FileChips } from "@/pages/conversation/file-chips"

import { FilePage } from "@/pages/files/file-page"
import { pageOf } from "@/pages/files/fixture"
import type { FileData } from "@/pages/files/types"
import { renderPage } from "@/test/render"

const at = "/instances/p1/file?path=docs%2Fplan.md"

describe("review 38", () => {
  it("draws a sheet with an empty row (the server sends null for it)", async () => {
    const page = pageOf({
      Name: "book.xlsx",
      Kind: "office",
      Parts: [
        {
          Title: "Sheet 1",
          Lines: null,
          Rows: [["1"], null, ["3"]] as unknown as string[][],
        },
      ],
    }) as FileData
    renderPage(at, "/instances/:id/file", <FilePage />, { [at]: page })
    const body = await screen.findByTestId("file-body")
    const sheet = within(body).getByRole("region", { name: "Sheet 1" })
    expect(within(sheet).getAllByRole("cell").length).toBe(2)
  })

  it("leaves a ctrl-click or cmd-click on a file chip to the browser (a new tab)", () => {
    const onOpen = vi.fn(() => true)
    render(
      <FileChips
        files={{
          Shown: [{ Path: "a.md", Name: "a.md", Look: "doc", Gone: "" }],
          More: null,
          Removed: null,
          Unlisted: 0,
        }}
        instance="p1"
        from="/instances/p1/threads/1"
        onOpen={onOpen}
      />
    )
    const chip = screen.getByTestId("file-chip")
    const notPrevented = fireEvent.click(chip, { ctrlKey: true })
    expect(onOpen).not.toHaveBeenCalled()
    expect(notPrevented).toBe(true)
  })
})
