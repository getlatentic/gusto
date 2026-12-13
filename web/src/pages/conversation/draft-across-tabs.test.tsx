import { useState } from "react"
import { fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { FilePanel } from "@/pages/conversation/file-panel"
import type { ChangesData, ConversationData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const first = "/instances/p1/threads/1/changes/t1"
const second = "/instances/p1/threads/1/changes/t2"

function changesOf(turn: string): ChangesData {
  return {
    Turn: turn,
    Said: "fix it",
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
      Raw: `/jobs/${turn}/files/diff.patch`,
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
}

function Panel() {
  const [current, setCurrent] = useState(first)
  return (
    <FilePanel
      page={{} as ConversationData}
      open={[
        { href: first, name: "Changes: first" },
        { href: second, name: "Changes: second" },
      ]}
      current={current}
      onShow={setCurrent}
      onClose={vi.fn()}
      onCloseAll={vi.fn()}
      onOpen={vi.fn()}
      onSent={vi.fn()}
    />
  )
}

describe("a comment draft beside the conversation", () => {
  // The person writes a comment on one reply's changes, looks at another reply's changes in the next tab to compare, and comes
  // back: what they wrote is gone with no word of it, as it would be across the switch to everything, which keeps it.
  it("keeps a comment's draft across a switch of tabs and back", async () => {
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <Panel />,
      {
        [first]: changesOf("t1"),
        [second]: changesOf("t2"),
      }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    fireEvent.change(screen.getByRole("textbox"), {
      target: { value: "is this right?" },
    })
    fireEvent.click(screen.getByRole("tab", { name: "Changes: second" }))
    await screen.findByRole("button", {
      name: "Comment on hello.go added line 2",
    })
    fireEvent.click(screen.getByRole("tab", { name: "Changes: first" }))
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    expect((screen.getByRole("textbox") as HTMLTextAreaElement).value).toBe(
      "is this right?"
    )
  })
})
