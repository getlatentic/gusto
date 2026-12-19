import { fireEvent, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { FilePage } from "@/pages/files/file-page"
import { answerPosts, pageOf } from "@/pages/files/fixture"
import { renderPage } from "@/test/render"

const at = "/instances/p1/file?path=docs%2Fplan.md"

afterEach(() => vi.unstubAllGlobals())

describe("review 63: a file saved after the session ended", () => {
  // Every other form sent by the app loads the page again when answered 401, which takes the person to sign in and back
  // (lib/forms.ts, round 55). The file editor sends its own request and says only "it was not saved".
  it("loads the page again, as a sent form does, when the save is answered 401", async () => {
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
    await screen.findByRole("alert")
    expect(reload).toHaveBeenCalled()
  })
})
