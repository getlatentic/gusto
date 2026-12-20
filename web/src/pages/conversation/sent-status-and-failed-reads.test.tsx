import { act, fireEvent, screen, within } from "@testing-library/react"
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
  return { answers }
}

describe("the sent status and failed reads", () => {
  // A person keeps typing a follow-up while a comment is on its way, so focus stays in the box when it lands and "Sent to Ada." is
  // not focused. It is then announced only as a live region, and a role="status" element inserted already holding its text is not
  // read by screen readers: the region must be in the page before the words are put in it.
  it("announces Sent through a status region that was there before it landed", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: changes }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    const { answers } = heldPosts()
    const box = screen.getByRole("textbox") as HTMLTextAreaElement
    fireEvent.change(box, { target: { value: "why 1?" } })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    box.focus()
    fireEvent.change(box, { target: { value: "why 1? and also" } })
    const view = screen.getByTestId("turn-changes")
    const region = within(view).queryByRole("status")
    await act(async () => {
      answers[0]("/instances/p1/threads/1#t2")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(document.activeElement).toBe(screen.getByRole("textbox"))
    expect(region).not.toBeNull()
    expect(region?.textContent).toContain("Sent to Ada.")
  })

  // The person writes a comment on the reply's own changes and switches to everything that changed; reading that fails once. The
  // whole view is replaced by "This could not be read" with nothing to switch back by: the reply's own changes, and the draft kept
  // for them, can be reached again only by closing the changes.
  it("keeps a way back to the reply's own changes when everything could not be read", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: { ...changes, Split: true, Own: true } }
    )
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) =>
        path.includes("whole=1")
          ? Promise.resolve(new Response("busy", { status: 503 }))
          : before(path, init)
      )
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(
      screen.getByRole("button", { name: "Show everything that changed" })
    )
    await screen.findByText(/could not be read/, {}, { timeout: 8000 })
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Show only this reply's changes",
      })
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    expect((screen.getByRole("textbox") as HTMLTextAreaElement).value).toBe(
      "why 1?"
    )
  }, 15000)

  // A comment that lands makes every page's data read again. When that read of the changes fails once, the diff the person was
  // reading, and "Sent to Ada.", are replaced by "This could not be read", though the data already shown is still good.
  it("keeps the changes and Sent shown when reading them again after a send fails", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: changes }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          const response = new Response("", { status: 200 })
          Object.defineProperty(response, "url", {
            value: new URL("/instances/p1/threads/1#t2", location.origin).href,
          })
          return Promise.resolve(response)
        }
        if (path.includes("/changes/"))
          return Promise.resolve(new Response("busy", { status: 503 }))
        return before(path, init)
      })
    )
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    await act(async () => {
      await new Promise((settle) => setTimeout(settle, 6000))
    })
    expect(screen.queryByText(/could not be read/)).toBeNull()
    expect(screen.queryByText("Sent to Ada.")).not.toBeNull()
  }, 15000)
})
