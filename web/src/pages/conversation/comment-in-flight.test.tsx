import { act, fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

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

// heldPosts makes each POST wait until the test answers it, and counts them.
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
  const posts = () =>
    fetcher.mock.calls.filter(([, init]) => init?.method === "POST").length
  return { answers, posts }
}

function draw() {
  renderPage(
    "/instances/p1/threads/1",
    "/instances/:id/threads/:thread",
    <TurnChanges href={href} onSent={vi.fn()} />,
    { [href]: changes }
  )
}

const openLine = async (name: string) =>
  fireEvent.click(await screen.findByRole("button", { name }))

describe("a comment in flight", () => {
  // The person sends, puts the box away with Escape while the comment is on its way, and the server takes it. The draft is
  // cleared only when the same box is still open, so the words already sent come back in the next box opened, ready to be
  // sent a second time.
  it("does not come back as a draft once the server took it", async () => {
    draw()
    await openLine("Comment on hello.go added line 2")
    const { answers } = heldPosts()
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.keyDown(screen.getByRole("textbox"), { key: "Escape" })
    await act(async () => {
      answers[0]("/instances/p1/threads/1#t2")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(await screen.findByText("Sent to Ada.")).toBeTruthy()
    await openLine("Comment on hello.go unchanged line 1")
    expect((screen.getByRole("textbox") as HTMLTextAreaElement).value).toBe("")
  })

  // The box knows it is sending only while it is drawn. Opening another line's box while a comment is on its way draws a new
  // box, not sending, holding the same draft, so the same comment can be sent twice before the first answer comes back.
  it("cannot be sent again from another line's box before it lands", async () => {
    draw()
    await openLine("Comment on hello.go added line 2")
    const { posts } = heldPosts()
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    await openLine("Comment on hello.go unchanged line 1")
    const again = screen.getByRole("button", { name: "Send to Ada" })
    fireEvent.click(again)
    await act(async () => {
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(posts()).toBe(1)
  })

  // The person sends, then switches to everything that changed while the comment is on its way. The view is drawn afresh under a
  // new key, so the refusal is set on the view that is gone: nothing says the comment was not sent.
  it("still says the server refused it after the view changed", async () => {
    const wholeHref = `${href}?whole=1`
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      {
        [href]: { ...changes, Split: true, Own: true },
        [wholeHref]: { ...changes, Split: true, Own: false },
      }
    )
    await openLine("Comment on hello.go added line 2")
    const { answers } = heldPosts()
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.click(
      screen.getByRole("button", { name: "Show everything that changed" })
    )
    await screen.findByRole("button", {
      name: "Show only this reply's changes",
    })
    await act(async () => {
      answers[0]("/instances/p1/threads/1?refused=the+room+is+archived")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(screen.queryByText(/the room is archived/)).not.toBeNull()
  })

  // The textarea stays editable while a comment is on its way. Words the person adds then are not part of what was sent, but the
  // answer clears the whole draft, so they are lost.
  it("keeps words typed while it was sending", async () => {
    draw()
    await openLine("Comment on hello.go added line 2")
    const { answers } = heldPosts()
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1? and also" },
    })
    await act(async () => {
      answers[0]("/instances/p1/threads/1#t2")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    const box = screen.queryByRole("textbox") as HTMLTextAreaElement | null
    expect(box?.value ?? "").toContain("and also")
  })
})
