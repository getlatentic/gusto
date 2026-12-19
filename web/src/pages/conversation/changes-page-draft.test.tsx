import { act, fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { ChangesPage } from "@/pages/conversation/changes-page"
import type { ChangesData } from "@/pages/conversation/types"
import { renderRoutes } from "@/test/render"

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

describe("the changes page of its own", () => {
  // On a narrow window the changes are a page of their own, and a comment that lands sends the person to the conversation. Words
  // typed in the box while the comment was on its way are not part of what was sent, and must not be thrown away with the page.
  it("keeps words typed while a comment was sending", async () => {
    renderRoutes(
      href,
      () => ({
        children: [
          {
            path: "/instances/:id/threads/:thread/changes/:turn",
            element: <ChangesPage />,
          },
          {
            path: "/instances/:id/threads/:thread",
            element: <p>the conversation</p>,
          },
        ],
      }),
      { [href]: changes }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    const { answers } = heldPosts()
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1? and also" },
    })
    await act(async () => {
      answers[0]("/instances/p1/threads/1")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    const box = screen.queryByRole("textbox") as HTMLTextAreaElement | null
    expect(box?.value ?? "").toContain("and also")
  })
})
