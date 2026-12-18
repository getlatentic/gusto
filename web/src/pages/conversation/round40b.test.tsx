import { act, render } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

vi.mock("highlight.js/lib/common", async () => {
  throw new Error("Failed to fetch dynamically imported module")
})

import { CodeView } from "@/pages/files/code-view"

describe("review 40: the code view", () => {
  it("keeps showing the file's text when the colouring cannot be loaded", async () => {
    vi.spyOn(console, "error").mockImplementation(() => {})
    let container!: HTMLElement
    let caught: unknown
    try {
      await act(async () => {
        container = render(
          <CodeView text={"package main\n"} language="go" />
        ).container
      })
      await act(async () => {
        await new Promise((done) => setTimeout(done, 100))
      })
    } catch (err) {
      caught = err
    }
    expect(String(caught)).toBe("undefined")
    expect(container.textContent).toContain("package main")
  })
})
