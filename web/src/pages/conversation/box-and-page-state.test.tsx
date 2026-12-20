import { act, fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { ChangesPage } from "@/pages/conversation/changes-page"
import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import { renderPage, renderRoutes } from "@/test/render"
import { useNavigate } from "react-router"

const base = "/instances/p1/threads/1"
const href = `${base}/changes/t1`

const page = (turn: string, file: string): ChangesData => ({
  Turn: turn,
  Said: "add a greeting",
  Conversation: base,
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
    Raw: `/jobs/${turn}/files/diff.patch`,
    Whole: "1 KB",
    Shown: "1 KB",
    Empty: false,
    Files: [
      {
        Name: file,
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
})

function heldPosts() {
  const before = globalThis.fetch
  const answers: ((landed: string) => void)[] = []
  const fetcher = vi.fn((path: string, init?: RequestInit) => {
    if (init?.method !== "POST") return before(path, init)
    return new Promise<Response>((resolve) => {
      answers.push((landed) => {
        const response = new Response("", { status: 200 })
        Object.defineProperty(response, "url", {
          value: new URL(landed, location.origin).href,
        })
        resolve(response)
      })
    })
  })
  vi.stubGlobal("fetch", fetcher)
  return { answers, fetcher }
}

const openLine = async (name: string) =>
  fireEvent.click(await screen.findByRole("button", { name }))

describe("a comment box and the changes page", () => {
  // The person sends from one line, opens another line's box while it is on its way, and the send lands: the box they just
  // opened stays open.
  it("keeps the box opened while a send was in flight", async () => {
    renderPage(
      base,
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: page("t1", "hello.go") }
    )
    await openLine("Comment on hello.go added line 2")
    const { answers } = heldPosts()
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "why?" } })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    await openLine("Comment on hello.go unchanged line 1")
    expect(screen.queryByRole("textbox")).not.toBeNull()
    await act(async () => {
      answers[0](`${base}#t2`)
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(screen.queryByRole("textbox")).not.toBeNull()
  })

  // Going from one turn's changes page to another's starts afresh: words written about the first are not sent about the second.
  it("does not carry a draft from one turn's changes page to another's", async () => {
    const other = `${base}/changes/t2`
    function Hop() {
      const go = useNavigate()
      return <button onClick={() => go(other)}>hop</button>
    }
    renderRoutes(
      href,
      () => ({
        path: "/instances/:id/threads/:thread/changes/:turn",
        element: (
          <>
            <Hop />
            <ChangesPage />
          </>
        ),
      }),
      { [href]: page("t1", "hello.go"), [other]: page("t2", "other.go") }
    )
    await openLine("Comment on hello.go added line 2")
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "about t1" },
    })
    fireEvent.click(screen.getByText("hop"))
    await screen.findByRole("button", {
      name: "Comment on other.go added line 2",
    })
    const box = screen.queryByRole("textbox") as HTMLTextAreaElement | null
    expect(box?.value ?? "").toBe("")
  })
})
