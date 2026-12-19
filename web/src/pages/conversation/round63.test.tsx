import { fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { FilePage } from "@/pages/files/file-page"
import { answerPosts, pageOf } from "@/pages/files/fixture"
import { renderPage } from "@/test/render"

const at = "/instances/p1/file?path=docs%2Fplan.md"

afterEach(() => vi.unstubAllGlobals())

describe("review 63: a file saved after the session ended", () => {
  // Loading the page again would lose what was written, so the editor says the person was signed out and keeps the text (round 64).
  it("says the person was signed out and keeps the text when the save is answered 401", async () => {
    renderPage(at, "/instances/:id/file", <FilePage />, {
      [at]: pageOf(
        { Editable: true, Source: "# Plan", Hash: "h1" },
        { Save: "/instances/p1/file?path=docs%2Fplan.md" }
      ),
    })
    fireEvent.click(await screen.findByRole("button", { name: "Edit" }))
    const reload = vi.fn()
    vi.stubGlobal("location", { ...window.location, reload })
    answerPosts(401, "sign in first")
    fireEvent.change(screen.getByTestId("file-text"), {
      target: { value: "mine" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Save" }))
    expect((await screen.findByRole("alert")).textContent).toMatch(/signed out/)
    expect(reload).not.toHaveBeenCalled()
    expect((screen.getByTestId("file-text") as HTMLTextAreaElement).value).toBe(
      "mine"
    )
  })
})
