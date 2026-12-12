import { fireEvent, screen, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { TurnChanges } from "@/pages/conversation/turn-changes"
import type { ChangesData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const href = "/instances/p1/threads/1/changes/t1"

function changesOf(over: Partial<ChangesData> = {}): ChangesData {
  return {
    Turn: "t1",
    Said: "add a greeting",
    Conversation: "/instances/p1/threads/1",
    Room: false,
    Agent: "Ada",
    Done: true,
    Own: false,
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
          Removed: 1,
          Hunks: [
            {
              Header: "@@ -1,2 +1,2 @@",
              Lines: [
                { Kind: "context", Old: 1, New: 1, Text: "package main" },
                { Kind: "removed", Old: 2, New: 0, Text: 'var s = "hi"' },
                { Kind: "added", Old: 0, New: 2, Text: 'var s = "hello"' },
              ],
            },
          ],
        },
      ],
    },
    ...over,
  }
}

function draw(data: ChangesData, onSent = vi.fn()) {
  const drawn = renderPage(
    "/instances/p1/threads/1",
    "/instances/:id/threads/:thread",
    <TurnChanges href={href} onSent={onSent} />,
    { [href]: data }
  )
  return { ...drawn, onSent }
}

// answerSay answers a message sent from the page as the server does: by sending the person on to the conversation.
function answerSay(landed: string) {
  const before = globalThis.fetch
  const sent = vi.fn(async (path: string, init?: RequestInit) => {
    if (init?.method !== "POST") return before(path, init)
    const answer = new Response("", { status: 200 })
    Object.defineProperty(answer, "url", {
      value: new URL(landed, location.origin).href,
    })
    return answer
  })
  vi.stubGlobal("fetch", sent)
  return sent
}

function posted(sent: ReturnType<typeof answerSay>) {
  return sent.mock.calls.filter(([, init]) => init?.method === "POST").at(-1)!
}

describe("a turn's changes", () => {
  it("are each file the turn changed, with its lines", async () => {
    draw(changesOf())
    const changes = await screen.findByTestId("turn-changes")
    expect(within(changes).getByText("hello.go")).toBeTruthy()
    expect(within(changes).getByText('var s = "hello"')).toBeTruthy()
    expect(
      within(changes).getByText("1 file changed in this reply.")
    ).toBeTruthy()
  })

  it("say a pull's files are left out when the turn pulled", async () => {
    draw(changesOf({ Own: true }))
    expect(
      await screen.findByText(/Files a pull or merge brought in are left out/)
    ).toBeTruthy()
  })

  it("send a comment on a line to the agent, quoting the file and line", async () => {
    const { onSent } = draw(changesOf())
    fireEvent.click(
      (await screen.findAllByRole("button", { name: "Comment on line 2" }))[0]
    )
    const sent = answerSay("/instances/p1/threads/1#t2")
    fireEvent.change(
      screen.getByRole("textbox", { name: "Tell Ada about this line" }),
      { target: { value: "say hello to the world" } }
    )
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    await screen.findByText("Sent to Ada.")
    const [path, init] = posted(sent)
    expect(String(path)).toMatch(/\/instances\/p1\/threads\/1\/say$/)
    expect(new URLSearchParams(String(init?.body)).get("said")).toBe(
      'About hello.go, the line 2 it removed:\n> var s = "hi"\n\nsay hello to the world'
    )
    expect(onSent).toHaveBeenCalledWith("/instances/p1/threads/1#t2")
  })

  it("name the agent a comment asks in a room", async () => {
    draw(changesOf({ Room: true }))
    fireEvent.click(
      (await screen.findAllByRole("button", { name: "Comment on line 2" }))[1]
    )
    const sent = answerSay("/instances/p1/threads/1#t2")
    fireEvent.change(
      screen.getByRole("textbox", { name: "Tell Ada about this line" }),
      { target: { value: "nice" } }
    )
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    await screen.findByText("Sent to Ada.")
    const body = posted(sent)[1]?.body as FormData
    expect(String(body.get("said"))).toMatch(/^@Ada About hello.go, line 2:/)
  })

  it("say why the server refused a comment, and not that it was sent", async () => {
    const { onSent } = draw(changesOf())
    fireEvent.click(
      (await screen.findAllByRole("button", { name: "Comment on line 2" }))[1]
    )
    answerSay("/instances/p1/threads/1?refused=the+room+is+archived")
    fireEvent.change(
      screen.getByRole("textbox", { name: "Tell Ada about this line" }),
      { target: { value: "nice" } }
    )
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    expect((await screen.findByRole("alert")).textContent).toBe(
      "That was not sent: the room is archived"
    )
    expect(screen.queryByText("Sent to Ada.")).toBeNull()
    expect(onSent).not.toHaveBeenCalled()
  })

  it("open one box for a path git lists twice", async () => {
    const data = changesOf()
    const file = data.Patch!.Files![0]
    data.Patch!.Files = [file, { ...file }]
    data.Files = 2
    draw(data)
    fireEvent.click(
      (await screen.findAllByRole("button", { name: "Comment on line 1" }))[0]
    )
    expect(screen.getAllByRole("textbox")).toHaveLength(1)
  })

  it("count the whole patch, and say a cut one lists only the first files", async () => {
    draw(changesOf({ Files: 400 }))
    expect(
      await screen.findByText(
        "400 files changed in this reply. The first 1 are shown."
      )
    ).toBeTruthy()
  })

  it("offer no comment when the agent that made them has left the room", async () => {
    draw(changesOf({ Room: true, Agent: "" }))
    expect(await screen.findByText(/has left the room/)).toBeTruthy()
    expect(screen.queryByRole("button", { name: /Comment on line/ })).toBeNull()
  })

  it("say there is nothing to show for a turn with no record", async () => {
    draw(changesOf({ Patch: null }))
    expect(await screen.findByText("Nothing was recorded.")).toBeTruthy()
  })
})
