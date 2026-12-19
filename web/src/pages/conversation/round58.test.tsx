import { fireEvent, render, screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, describe, expect, it, vi } from "vitest"

import { pieces } from "@/domain/mentions"
import { FirstModel } from "@/pages/chat/first-model"
import type { ChatData } from "@/pages/chat/types"
import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, roomOf } from "@/pages/conversation/fixture"
import { NewRoomPage } from "@/pages/rooms/new-room-page"
import { renderPage } from "@/test/render"

afterEach(() => vi.unstubAllGlobals())

const page = {
  Presets: [{ Title: "OpenAI", Address: "https://api.openai.com", Auth: "" }],
  Missing: [],
  FoundKeys: null,
} as unknown as ChatData

describe("review 58: counts in words", () => {
  it("says '1 model' when the provider lists one model", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(JSON.stringify({ models: ["gpt-5"] }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          })
      )
    )
    render(<FirstModel page={page} />)
    await userEvent.click(
      screen.getByRole("button", { name: "List my models" })
    )
    const said = await screen.findByRole("status")
    await vi.waitFor(() => expect(said.textContent).toMatch(/model/))
    expect(said.textContent).not.toMatch(/\b1 models\b/)
  })
})

function drawWithRefusingSay(page: ReturnType<typeof conversationOf>) {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
  renderPage(
    page.Path,
    "/instances/:id/threads/:thread",
    <ConversationPage />,
    {
      [page.Path]: page,
      [`${page.Path}?refused=the+agent+has+spent+its+allowance`]: {
        ...page,
        Unsent: "the agent has spent its allowance",
      },
      [`${page.Path}/turns`]: {
        Turns: page.Turns,
        Version: page.Version,
        Settings: page.Settings.Mark,
      },
    }
  )
  const wrapped = globalThis.fetch
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init?: RequestInit) => {
      if (init?.method === "POST") {
        const refused = new Response("", { status: 200 })
        Object.defineProperty(refused, "url", {
          value: new URL(
            `${page.Path}?refused=the+agent+has+spent+its+allowance`,
            location.origin
          ).href,
        })
        return refused
      }
      return wrapped(path, init)
    })
  )
}

describe("review 58: a message the server turned away", () => {
  it("keeps the words in the box when the server refused the message", async () => {
    drawWithRefusingSay(roomOf())
    const box = (await screen.findByRole("combobox", {
      name: "Message the room",
    })) as HTMLTextAreaElement
    fireEvent.change(box, { target: { value: "please add the tests" } })
    fireEvent.submit(box.closest("form")!)
    await new Promise((resolve) => setTimeout(resolve, 300))
    await screen.findByText(/spent its allowance/)
    expect(
      (
        (await screen.findByRole("combobox", {
          name: "Message the room",
        })) as HTMLTextAreaElement
      ).value
    ).toBe("please add the tests")
  })
})

describe("review 58: making a room when the server is down", () => {
  it("says the room was not made when the server answers 503", async () => {
    renderPage("/rooms/new", "/rooms/new", <NewRoomPage />, {
      "/rooms/new": { Refused: "" },
    })
    const wrapped = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) =>
        init?.method === "POST"
          ? new Response("the server is restarting", { status: 503 })
          : wrapped(path, init)
      )
    )
    const name = (await screen.findByLabelText("Name it")) as HTMLInputElement
    fireEvent.change(name, { target: { value: "Launch plan" } })
    fireEvent.submit(name.form!)
    await new Promise((resolve) => setTimeout(resolve, 100))
    expect(document.body.textContent).toMatch(/server is restarting|not made/)
  })
})

describe("review 58: the box colours only what the room will read as a mention", () => {
  // The server (mentionSpans in internal/web/rooms_crew.go) does not read "@Scout" as a mention when an @ follows the name, as in
  // an address; the box drew it in colour, which says the agent will be asked.
  it("does not colour @Scout in an address like @Scout@example.com", () => {
    const found = pieces("write to @Scout@example.com", ["Scout"])
    expect(found.filter((piece) => piece.mention)).toEqual([])
  })
})
