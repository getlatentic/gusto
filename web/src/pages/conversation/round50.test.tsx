import { act, fireEvent, screen } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf } from "@/pages/conversation/fixture"

import { docs } from "@/pages/files/fixture"
import { FilesPage } from "@/pages/files/files-page"
import { renderPage } from "@/test/render"

beforeEach(() => {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
})

describe("round 50", () => {
  // The page is read again after every send; when that one read fails, the conversation is replaced by the error and the box,
  // with what the person has written in it since, goes (TurnChanges keeps what it had shown for this; the conversation does not).
  it("keeps the conversation and the box when reading it again fails", async () => {
    const page = conversationOf()
    renderPage(
      page.Path,
      "/instances/:id/threads/:thread",
      <ConversationPage />,
      {
        [page.Path]: page,
        [`${page.Path}/turns`]: {
          Turns: page.Turns,
          Version: page.Version,
          Settings: page.Settings.Mark,
        },
      }
    )
    const box = (await screen.findByTestId(
      "message-box"
    )) as HTMLTextAreaElement
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          const landed = new Response("", { status: 200 })
          Object.defineProperty(landed, "url", {
            value: new URL(`${page.Path}#t2`, location.origin).href,
          })
          return landed
        }
        if (String(path) === `/app/api${page.Path}`)
          return new Response("busy", { status: 503 })
        return before(path, init)
      })
    )
    fireEvent.change(box, { target: { value: "first" } })
    await act(async () => {
      fireEvent.submit(box.closest("form")!)
      await new Promise((resolve) => setTimeout(resolve, 100))
    })
    expect(screen.queryByText(/could not be read/)).toBeNull()
    expect(screen.queryByTestId("message-box")).not.toBeNull()
  })

  // The server lists at most 1000 files of a folder and sets filesCut; the folder dialog says so, the Files page does not.
  it("the Files page says when the folder holds more files than it lists", async () => {
    renderPage("/files?at=p1%2Fdocs", "/files", <FilesPage />, {
      "/files?at=p1%2Fdocs": { Here: { ...docs, filesCut: true }, Back: "" },
    })
    await screen.findByTestId("files-list")
    expect(screen.getByText(/only the first .* files/i)).toBeTruthy()
  })
})
