import { useState } from "react"
import { act, fireEvent, screen, waitFor } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { CommentNote } from "@/pages/conversation/comment-note"
import { FilePanel } from "@/pages/conversation/file-panel"
import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData, ConversationData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

function changesOf(over: Partial<ChangesData> = {}): ChangesData {
  return {
    Turn: "t1",
    Said: "add a greeting",
    Conversation: "/instances/p1/threads/1",
    Room: false,
    Agent: "Ada",
    Unasked: "",
    Done: true,
    Split: true,
    Own: true,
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
      Name: "turn.patch",
      Raw: "/jobs/t1/files/turn.patch",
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
    ...over,
  }
}

describe("the switch between the reply's changes and everything", () => {
  // While everything is being read, the old view stays drawn and its switch still reads "Show everything that changed". Pressing
  // it again (the first press seemed to do nothing) flips the view back to the reply's own changes: the button does the opposite
  // of what it says.
  it("shows everything when Show everything is pressed twice while it loads", async () => {
    const own = changesOf()
    const everything = changesOf({ Own: false, Files: 2 })
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: own }
    )
    await screen.findByText("hello.go")
    const before = globalThis.fetch
    let answer: (response: Response) => void = () => {}
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) =>
        path.includes("whole=1")
          ? new Promise<Response>((resolve) => (answer = resolve))
          : before(path, init)
      )
    )
    fireEvent.click(
      screen.getByRole("button", { name: "Show everything that changed" })
    )
    // The read of everything has not come back; the button still offers everything.
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Show everything that changed",
      })
    )
    await act(async () => {
      answer(
        new Response(JSON.stringify(everything), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      )
      await new Promise((resolve) => setTimeout(resolve, 50))
    })
    expect(
      await screen.findByRole(
        "button",
        { name: "Show only this reply's changes" },
        { timeout: 2000 }
      )
    ).toBeTruthy()
  }, 15000)
})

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

describe("a comment sending when its tab is closed", () => {
  // The person sends a comment and closes the changes' tab while it sends. The server refuses it (the agent is past its
  // allowance, say). Nothing tells them: the refusal was only ever to be said in the closed tab, and the conversation is not
  // told, so they believe the agent was asked.
  it("still says the server refused it", async () => {
    const onSent = vi.fn()
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <Panel onSent={onSent} />,
      { [href]: changesOf({ Split: false, Own: false }) }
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
    fireEvent.click(
      screen.getByRole("button", { name: "Close Changes: add a greeting" })
    )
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
    await waitFor(() => {
      const told =
        screen.queryByText(/spent its allowance/) !== null ||
        onSent.mock.calls.some(([landed]) => String(landed).includes("refused"))
      expect(told).toBe(true)
    })
  }, 15000)
})
