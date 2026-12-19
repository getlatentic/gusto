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

  it("name what a pull brought, and offer everything that changed", async () => {
    const wholeHref = `${href}?whole=1`
    const own = changesOf({
      Split: true,
      Own: true,
      LeftOut: ["pulled.txt"],
      LeftOutCount: 3,
      AlsoBrought: ["shared.txt"],
      AlsoBroughtCount: 1,
    })
    const everything = changesOf({ Split: true, Own: false, Files: 4 })
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: own, [wholeHref]: everything }
    )
    const pulled = await screen.findByText("pulled.txt")
    expect(pulled.tagName).toBe("BDI")
    expect(pulled.parentElement?.parentElement?.textContent).toMatch(
      /Left out: pulled.txt and 2 more\./
    )
    expect(
      screen.getByText("shared.txt").parentElement?.parentElement?.textContent
    ).toMatch(
      /Also changed by what was brought, so look at them whole: shared.txt\./
    )
    fireEvent.click(
      screen.getByRole("button", { name: "Show everything that changed" })
    )
    expect(
      await screen.findByText(/^4 files changed in this reply\./)
    ).toBeTruthy()
    expect(
      screen.getByRole("button", { name: "Show only this reply's changes" })
    ).toBeTruthy()
  })

  it("keep focus on the switch between the reply's changes and everything", async () => {
    const wholeHref = `${href}?whole=1`
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      {
        [href]: changesOf({ Split: true, Own: true }),
        [wholeHref]: changesOf({ Split: true, Own: false }),
      }
    )
    const toggle = await screen.findByRole("button", {
      name: "Show everything that changed",
    })
    toggle.focus()
    fireEvent.click(toggle)
    const back = await screen.findByRole("button", {
      name: "Show only this reply's changes",
    })
    expect(document.activeElement).toBe(back)
  })

  it("say a room's archived, not that its agent left", async () => {
    draw(changesOf({ Room: true, Agent: "", Unasked: "archived" }))
    expect(await screen.findByText(/The room is archived/)).toBeTruthy()
    expect(screen.queryByText(/has left the room/)).toBeNull()
  })

  it("close an open comment box when the view changes", async () => {
    const wholeHref = `${href}?whole=1`
    const own = changesOf({ Split: true, Own: true })
    const everything = changesOf({ Split: true, Own: false })
    renderPage(
      "/instances/p1/threads/1",
      "/instances/:id/threads/:thread",
      <TurnChanges href={href} onSent={vi.fn()} />,
      { [href]: own, [wholeHref]: everything }
    )
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    fireEvent.click(
      screen.getByRole("button", { name: "Show everything that changed" })
    )
    await screen.findByRole("button", {
      name: "Show only this reply's changes",
    })
    expect(screen.queryByRole("textbox")).toBeNull()
  })

  it("send a comment on a line to the agent, naming the file and line", async () => {
    const { onSent } = draw(changesOf())
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go removed line 2",
      })
    )
    const sent = answerSay("/instances/p1/threads/1#t2")
    fireEvent.change(
      screen.getByRole("textbox", {
        name: "Tell Ada about hello.go removed line 2",
      }),
      { target: { value: "say hello to the world" } }
    )
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    await screen.findByText("Sent to Ada.")
    const [path, init] = posted(sent)
    expect(String(path)).toMatch(
      /\/instances\/p1\/threads\/1\/changes\/t1\/comment$/
    )
    const form = Object.fromEntries(new URLSearchParams(String(init?.body)))
    expect(form).toEqual({
      file: "hello.go",
      quote: 'var s = "hi"',
      line: "2",
      side: "old",
      said: "say hello to the world",
    })
    expect(onSent).toHaveBeenCalledWith("/instances/p1/threads/1#t2", "")
  })

  it("close the box on Escape and give focus back to the line", async () => {
    draw(changesOf())
    const opener = await screen.findByRole("button", {
      name: "Comment on hello.go added line 2",
    })
    fireEvent.click(opener)
    fireEvent.keyDown(
      screen.getByRole("textbox", {
        name: "Tell Ada about hello.go added line 2",
      }),
      { key: "Escape" }
    )
    expect(screen.queryByRole("textbox")).toBeNull()
    expect(document.activeElement).toBe(opener)
  })

  it("say why the server refused a comment, and not that it was sent", async () => {
    const { onSent } = draw(changesOf())
    fireEvent.click(
      await screen.findByRole("button", {
        name: "Comment on hello.go added line 2",
      })
    )
    answerSay("/instances/p1/threads/1?refused=the+room+is+archived")
    fireEvent.change(
      screen.getByRole("textbox", {
        name: "Tell Ada about hello.go added line 2",
      }),
      { target: { value: "nice" } }
    )
    fireEvent.click(screen.getByRole("button", { name: "Send to Ada" }))
    expect((await screen.findByRole("alert")).textContent).toBe(
      "That comment was not sent: the room is archived"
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
      (
        await screen.findAllByRole("button", {
          name: "Comment on hello.go unchanged line 1",
        })
      )[0]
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
    draw(changesOf({ Room: true, Agent: "", Unasked: "left" }))
    expect(await screen.findByText(/has left the room/)).toBeTruthy()
    expect(screen.queryByRole("button", { name: /Comment on/ })).toBeNull()
  })

  // What git could not record is named, so a reader knows the diff may be missing changes.
  it("names what the record left out", async () => {
    draw(changesOf({ Unstaged: ["git~1", "deep/a"], UnstagedCount: 5 }))
    const note = await screen.findByText(/Git could not record everything/)
    expect(note.textContent).toContain(
      "Not recorded: git~1, deep/a and 3 more."
    )
  })

  it("says when nothing of the folder was recorded, and why", async () => {
    draw(
      changesOf({
        Unstaged: [".gitignore"],
        UnstagedCount: 1,
        UnstagedAll: true,
        Files: 0,
      })
    )
    const note = await screen.findByText(/could not record the folder at all/)
    expect(note.textContent).toContain("Because of: .gitignore.")
  })

  it("says nothing of what was left out when nothing was", async () => {
    draw(changesOf())
    await screen.findByText("hello.go")
    expect(screen.queryByText(/Git could not record everything/)).toBeNull()
  })

  it("say there is nothing to show for a turn with no record", async () => {
    draw(changesOf({ Patch: null }))
    expect(await screen.findByText("Nothing was recorded.")).toBeTruthy()
  })
})
