import { act, fireEvent, screen, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { useState } from "react"
import { Link, Outlet } from "react-router"

import { ChangesPage } from "@/pages/conversation/changes-page"
import { CommentNote } from "@/pages/conversation/comment-note"
import { FilePanel } from "@/pages/conversation/file-panel"
import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData, ConversationData } from "@/pages/conversation/types"
import { renderPage, renderRoutes } from "@/test/render"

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

const openLine = async (name: string) =>
  fireEvent.click(await screen.findByRole("button", { name }))

describe("a comment's outcome after its view changed", () => {
  // The person sends, switches to everything that changed, and that view cannot be read. The server then refuses the comment, and
  // the failed view says so.
  it("says a comment was refused while the view switched to could not be read", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: { ...changes, Split: true, Own: true } }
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
    await screen.findByText(/could not be read/)
    await act(async () => {
      answers[0]("/instances/p1/threads/1?refused=the+room+is+archived")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(screen.queryByText(/the room is archived/)).not.toBeNull()
  })

  // On a narrow window the changes are a page of their own. The person sends a comment and, while it is on its way, goes to
  // another page. When it lands, the person stays where they went.
  it("does not take the person back to the conversation after they left the changes page", async () => {
    renderRoutes(
      href,
      () => ({
        element: (
          <>
            <Link to="/files">Files</Link>
            <Outlet />
          </>
        ),
        children: [
          {
            path: "/instances/:id/threads/:thread/changes/:turn",
            element: <ChangesPage />,
          },
          {
            path: "/instances/:id/threads/:thread",
            element: <p>the conversation</p>,
          },
          { path: "/files", element: <p>the files</p> },
        ],
      }),
      { [href]: changes }
    )
    await openLine("Comment on hello.go added line 2")
    const { answers } = heldPosts()
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "why 1?" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.click(screen.getByRole("link", { name: "Files" }))
    await screen.findByText("the files")
    await act(async () => {
      answers[0]("/instances/p1/threads/1#t2")
      await new Promise((settle) => setTimeout(settle, 20))
    })
    expect(screen.queryByText("the files")).not.toBeNull()
    expect(screen.queryByText("the conversation")).toBeNull()
  })

  // Two turns' changes are open beside the conversation. The person sends a comment from each and closes both tabs while they are
  // on their way; the server refuses both. The conversation tells each.
  it("tells the person of each comment refused after its tab was closed", async () => {
    const second = "/instances/p1/threads/1/changes/t2"
    function Panel() {
      const [open, setOpen] = useState([
        { href, name: "Changes: one" },
        { href: second, name: "Changes: two" },
        { href: "/instances/p1/file?path=a.txt", name: "a.txt" },
      ])
      const [current, setCurrent] = useState(href)
      return (
        <>
          <CommentNote conversation="/instances/p1/threads/1" />
          <FilePanel
            page={{} as ConversationData}
            open={open}
            current={current}
            onShow={setCurrent}
            onClose={(closed) => {
              const left = open.filter((file) => file.href !== closed)
              setOpen(left)
              if (closed === current)
                setCurrent(left[left.length - 1]?.href ?? "")
            }}
            onCloseAll={vi.fn()}
            onOpen={vi.fn()}
            onSent={vi.fn()}
          />
        </>
      )
    }
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <Panel />,
      { [href]: changes, [second]: { ...changes, Turn: "t2" } }
    )
    const { answers } = heldPosts()
    await openLine("Comment on hello.go added line 2")
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "first comment" },
    })
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    fireEvent.click(screen.getByRole("tab", { name: "Changes: two" }))
    const shown = await screen.findByTestId("panel-changes")
    fireEvent.click(
      within(shown).getByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    fireEvent.change(within(shown).getByRole("textbox"), {
      target: { value: "second comment" },
    })
    fireEvent.click(within(shown).getByRole("button", { name: "Send to Ada" }))
    fireEvent.click(screen.getByRole("button", { name: "Close Changes: one" }))
    fireEvent.click(screen.getByRole("button", { name: "Close Changes: two" }))
    await act(async () => {
      answers[0]("/instances/p1/threads/1?refused=reason+one")
      answers[1]("/instances/p1/threads/1?refused=reason+two")
      await new Promise((settle) => setTimeout(settle, 50))
    })
    expect(screen.queryByText(/reason two/)).not.toBeNull()
    expect(screen.queryByText(/reason one/)).not.toBeNull()
  })
})
