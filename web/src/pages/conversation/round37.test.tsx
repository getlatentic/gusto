import { act, fireEvent, screen } from "@testing-library/react"
import { Link, Outlet } from "react-router"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, roomOf, turnOf } from "@/pages/conversation/fixture"
import { renderPage, renderRoutes } from "@/test/render"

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

describe("a message landing after the conversation was left", () => {
  it("does not take the person back to a conversation they left when their message lands", async () => {
    const page = conversationOf()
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
      }
    )
    const box = (await screen.findByTestId(
      "message-box"
    )) as HTMLTextAreaElement
    const before = globalThis.fetch
    let answer: (response: Response) => void = () => {}
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return before(path, init)
        return new Promise<Response>((resolve) => (answer = resolve))
      })
    )
    fireEvent.change(box, { target: { value: "hello" } })
    fireEvent.submit(box.closest("form")!)
    fireEvent.click(screen.getByRole("link", { name: "Go elsewhere" }))
    expect(await screen.findByText("The other page")).toBeTruthy()
    await act(async () => {
      const landed = new Response("", { status: 200 })
      Object.defineProperty(landed, "url", {
        value: new URL(`${page.Path}#t2`, location.origin).href,
      })
      answer(landed)
      await new Promise((resolve) => setTimeout(resolve, 50))
    })
    expect(screen.queryByText("The other page")).not.toBeNull()
  }, 15000)
})

describe("opening a turn's changes on a narrow window", () => {
  // At a narrow width the changes are a page of their own. The link is a plain anchor, so the browser loads the whole app again
  // and what the person wrote in the message box, which only the page holds, is gone.
  it("is opened inside the app, so the unsent message in the box is kept", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: false,
      media: query,
      addEventListener() {},
      removeEventListener() {},
    }))
    const page = conversationOf((page) => {
      page.Turns = [
        turnOf("t1", {
          Changes: {
            Href: "/instances/a/threads/1/changes/t1",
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
    fireEvent.change(box, { target: { value: "half a thought" } })
    const link = await screen.findByTestId("turn-changes-link")
    const notPrevented = fireEvent.click(link)
    expect(notPrevented).toBe(false)
  })
})

describe("attaching files to a message in a room", () => {
  // Choosing the file already attached again adds a second copy: the list shows it twice under one key, and the room gets it twice.
  it("does not attach the same file twice", async () => {
    const page = roomOf((page) => {
      page.AttachMost = 5
      page.AttachBytes = 1000
    })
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
    const input = (await screen.findByLabelText(
      "Attach files"
    )) as HTMLInputElement
    const file = new File(["x"], "plan.txt", { lastModified: 1 })
    fireEvent.change(input, { target: { files: [file] } })
    fireEvent.change(input, { target: { files: [file] } })
    const list = await screen.findByRole("list", {
      name: "Files attached to this message",
    })
    expect(list.querySelectorAll("li")).toHaveLength(1)
  })
})
