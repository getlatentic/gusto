import { fireEvent, render, screen, waitFor } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { FileEditor } from "@/pages/files/file-editor"

afterEach(() => vi.unstubAllGlobals())

describe("review 64", () => {
  // A save that finds the session ended reloads the page, which empties the text box: what the person wrote is gone, and
  // nothing keeps it (no storage, no warning, no reload held back).
  it("keeps the text of an edit when a save finds the session ended", async () => {
    const reload = vi.fn()
    const before = window.location
    Object.defineProperty(window, "location", {
      configurable: true,
      value: { ...before, reload },
    })
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("", { status: 401 }))
    )
    sessionStorage.clear()
    localStorage.clear()
    render(
      <FileEditor
        name="plan.md"
        save="/instances/p1/file/save"
        opened={{ text: "old", seen: "h1" }}
        onSaved={() => {}}
        onCancel={() => {}}
      />
    )
    fireEvent.change(screen.getByTestId("file-text"), {
      target: { value: "an hour of my writing" },
    })
    fireEvent.click(screen.getByTestId("file-save"))
    await waitFor(() => expect(screen.getByRole("alert")).toBeTruthy())
    const kept = [sessionStorage, localStorage].some((store) =>
      Object.keys(store).some((key) =>
        (store.getItem(key) ?? "").includes("an hour of my writing")
      )
    )
    Object.defineProperty(window, "location", {
      configurable: true,
      value: before,
    })
    expect(reload.mock.calls.length === 0 || kept).toBe(true)
  })
})
