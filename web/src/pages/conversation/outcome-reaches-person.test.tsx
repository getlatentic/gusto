import { useState } from "react"
import { act, fireEvent, screen, waitFor } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { CommentNote } from "@/pages/conversation/comment-note"
import { FilePanel } from "@/pages/conversation/file-panel"
import type { ChangesData, ConversationData } from "@/pages/conversation/types"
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

function Panel({ onSent }: { onSent: (landed: string) => void }) {
  const [open, setOpen] = useState([
    { href, name: "Changes: add a greeting" },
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
          if (closed === current) setCurrent(left[0]?.href ?? "")
        }}
        onCloseAll={vi.fn()}
        onOpen={vi.fn()}
        onSent={onSent}
      />
    </>
  )
}

async function startSending(onSent: (landed: string) => void) {
  renderPage(
    "/instances/p1/threads/1",
    "/instances/:id/threads/:thread",
    <Panel onSent={onSent} />,
    { [href]: changes }
  )
  fireEvent.click(
    await screen.findByRole("button", {
      name: "Comment on hello.go added line 2",
    })
  )
  fireEvent.change(screen.getByRole("textbox"), {
    target: { value: "why one?" },
  })
  const before = globalThis.fetch
  let answer: (response: Response) => void = () => {}
  vi.stubGlobal(
    "fetch",
    vi.fn((path: string, init?: RequestInit) => {
      if (init?.method !== "POST") return before(path, init)
      return new Promise<Response>((resolve) => (answer = resolve))
    })
  )
  fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
  return (response: Response) => answer(response)
}

function visibleAlertSays(words: RegExp) {
  return screen
    .queryAllByRole("alert")
    .some((alert) => words.test(alert.textContent ?? ""))
}

describe("a comment's outcome reaches the person", () => {
  // The tab is closed while the comment sends, and the server answers with an error (503, or the network drops). The conversation
  // says it was not sent.
  it("says a comment failed when its tab was closed while it sent", async () => {
    const onSent = vi.fn()
    const answer = await startSending(onSent)
    fireEvent.click(
      screen.getByRole("button", { name: "Close Changes: add a greeting" })
    )
    await act(async () => {
      answer(new Response("the server is restarting", { status: 503 }))
      await new Promise((resolve) => setTimeout(resolve, 50))
    })
    await waitFor(
      () => {
        const told =
          screen.queryByText(/server is restarting|not sent/) !== null ||
          onSent.mock.calls.length > 0
        expect(told).toBe(true)
      },
      { timeout: 1000 }
    )
  }, 15000)

  // The person switches to another tab of the panel while the comment sends. The changes stay drawn but hidden, so the refusal is
  // told on the conversation, where the person can see it.
  it("says a comment was refused when its tab was switched away while it sent", async () => {
    const onSent = vi.fn()
    const answer = await startSending(onSent)
    fireEvent.click(screen.getByRole("tab", { name: "a.txt" }))
    await act(async () => {
      const refused = new Response("", { status: 200 })
      Object.defineProperty(refused, "url", {
        value: new URL(
          "/instances/p1/threads/1?refused=the+agent+has+spent+its+allowance",
          location.origin
        ).href,
      })
      answer(refused)
      await new Promise((resolve) => setTimeout(resolve, 50))
    })
    await waitFor(
      () => {
        const told =
          visibleAlertSays(/spent its allowance/) ||
          onSent.mock.calls.some(([landed]) =>
            String(landed).includes("refused")
          )
        expect(told).toBe(true)
      },
      { timeout: 1000 }
    )
  }, 15000)
})
