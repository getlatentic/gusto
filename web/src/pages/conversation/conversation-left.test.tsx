import { act, fireEvent, screen } from "@testing-library/react"
import { Link, Outlet } from "react-router"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, turnOf } from "@/pages/conversation/fixture"
import type { ChangesData } from "@/pages/conversation/types"
import { renderRoutes } from "@/test/render"

const href = "/instances/a/threads/1/changes/t1"

const changes: ChangesData = {
  Turn: "t1",
  Said: "Draft the policy",
  Conversation: "/instances/a/threads/1",
  Room: false,
  Agent: "Scout",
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

beforeEach(() => {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: true,
    media: query,
    addEventListener() {},
    removeEventListener() {},
  }))
})

describe("a comment landing after the conversation was left", () => {
  // The conversation's address carries an earlier refusal. The person comments from the changes beside it, then goes to another
  // page before the comment lands. When it lands, the person stays where they went.
  it("does not take the person back to a conversation they left when a comment lands", async () => {
    const page = conversationOf((page) => {
      page.Turns = [
        turnOf("t1", {
          Changes: {
            Href: href,
            Files: 1,
            Added: 1,
            Removed: 0,
            LeftOut: 0,
            AlsoBrought: 0,
            Unrecorded: 0,
            UnrecordedAll: false,
          },
        }),
      ]
    })
    const at = `${page.Path}?refused=earlier`
    renderRoutes(
      at,
      () => ({
        path: "/",
        element: (
          <>
            <Link to="/elsewhere">Go elsewhere</Link>
            <Outlet />
          </>
        ),
        children: [
          {
            path: "/instances/:id/threads/:thread",
            element: <ConversationPage />,
          },
          { path: "/elsewhere", element: <p>The other page</p> },
        ],
      }),
      {
        [at]: page,
        [page.Path]: page,
        [`${page.Path}/turns`]: {
          Turns: page.Turns,
          Version: page.Version,
          Settings: page.Settings.Mark,
        },
        [href]: changes,
      }
    )
    fireEvent.click(await screen.findByTestId("turn-changes-link"))
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    fireEvent.change(
      screen.getByRole("textbox", { name: /Tell Scout about hello.go/ }),
      { target: { value: "why one?" } }
    )
    const before = globalThis.fetch
    let answer: (response: Response) => void = () => {}
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return before(path, init)
        return new Promise<Response>((resolve) => (answer = resolve))
      })
    )
    fireEvent.click(screen.getByRole("button", { name: "Send to Scout" }))
    fireEvent.click(screen.getByRole("link", { name: "Go elsewhere" }))
    expect(await screen.findByText("The other page")).toBeTruthy()
    await act(async () => {
      const landed = new Response("", { status: 200 })
      Object.defineProperty(landed, "url", {
        value: new URL("/instances/a/threads/1#t2", location.origin).href,
      })
      answer(landed)
      await new Promise((resolve) => setTimeout(resolve, 50))
    })
    expect(screen.queryByText("The other page")).not.toBeNull()
  }, 15000)
})
