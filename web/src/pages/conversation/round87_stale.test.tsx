import { act, fireEvent, screen } from "@testing-library/react"
import { expect, it, vi } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import type { DiffFile } from "@/pages/work/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"
const file = (Name: string): DiffFile => ({
  Name,
  Meta: null,
  Binary: false,
  Deleted: false,
  Added: 1,
  Removed: 0,
  Hunks: [
    {
      Header: "@@ -0,0 +1 @@",
      Lines: [{ Kind: "added", Old: 0, New: 1, Text: `in ${Name}` }],
    },
  ],
})
const page = (files: DiffFile[]): ChangesData => ({
  Turn: "t1",
  Said: "x",
  Conversation: "/instances/p1/threads/1",
  Room: false,
  Agent: "Ada",
  Unasked: "",
  Done: false,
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
    Name: "d",
    Raw: "/r",
    Whole: "1",
    Shown: "1",
    Empty: false,
    Files: files,
  } as never,
})

// The turn is still being written, so a refetch can list another file ahead of the one a box is open on.
it("keeps the open box under the line it quotes when the list grows ahead of it", async () => {
  const data: Record<string, unknown> = { [href]: page([file("b.txt")]) }
  renderPage(
    "/instances/p1/threads/1",
    "/instances/:id/threads/:thread",
    <TurnChanges href={href} onSent={vi.fn()} />,
    data
  )
  fireEvent.click(
    await screen.findByRole("button", { name: "Comment on b.txt added line 1" })
  )
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "hm" } })
  data[href] = page([file("a.txt"), file("b.txt")])
  const real = globalThis.fetch
  vi.stubGlobal(
    "fetch",
    vi.fn((p: string, init?: RequestInit) => {
      if (init?.method !== "POST") return real(p, init)
      const r = new Response("", { status: 200 })
      Object.defineProperty(r, "url", {
        value: new URL("/instances/p1/threads/1?refused=nope", location.origin)
          .href,
      })
      return Promise.resolve(r)
    })
  )
  fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
  await act(async () => {
    await new Promise((s) => setTimeout(s, 50))
  })
  await screen.findByText("a.txt")
  const box = screen.getByRole("textbox")
  const row = box.closest("[data-testid=patch-file]") as HTMLElement
  expect(row.querySelector("code")!.textContent).toBe(
    box
      .closest("form")!
      .querySelector("input[name=file]")!
      .getAttribute("value")
  )
})
