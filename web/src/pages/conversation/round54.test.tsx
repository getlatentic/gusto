import userEvent from "@testing-library/user-event"
import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { Provider } from "react-redux"
import { createMemoryRouter, type RouteObject } from "react-router"
import { RouterProvider } from "react-router/dom"
import { afterEach, describe, expect, it, vi } from "vitest"

import { TooltipProvider } from "@/components/ui/tooltip"
import { api } from "@/store/api"
import { makeStore } from "@/store"
import { FilesPage } from "@/pages/files/files-page"
import { FilePage } from "@/pages/files/file-page"
import { docs, pageOf, top } from "@/pages/files/fixture"
import { agentPageOf, membersOf } from "@/pages/members/fixture"
import { membersRoute } from "@/pages/members/members-routes"
import { renderRoutes } from "@/test/render"
import { useWatch } from "@/pages/work/use-watch"
import { compact } from "@/lib/format"
import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf } from "@/pages/conversation/fixture"

afterEach(() => vi.unstubAllGlobals())

// A server whose answers can be switched: up gives the data, down gives the status.
function server(data: Record<string, unknown>) {
  const state = { down: 0 }
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string) => {
      if (state.down)
        return new Response("upstream busy", { status: state.down })
      const key = path.replace(/^\/app\/api/, "")
      return new Response(JSON.stringify(data[key]), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    })
  )
  return state
}

function draw(at: string, route: RouteObject) {
  const store = makeStore()
  const router = createMemoryRouter([route], { initialEntries: [at] })
  render(
    <Provider store={store}>
      <TooltipProvider>
        <RouterProvider router={router} />
      </TooltipProvider>
    </Provider>
  )
  return store
}

describe("review 54: a page kept after a failed read says so", () => {
  it("files page says the list may be out of date when the read again fails", async () => {
    const down = server({ "/files?at=p1%2Fdocs": { Here: docs, Back: "" } })
    const store = draw("/files?at=p1%2Fdocs", {
      path: "/files",
      element: <FilesPage />,
    })
    await screen.findByText("plan.md")
    down.down = 503
    await act(async () => {
      store.dispatch(api.util.invalidateTags(["Page"]))
    })
    await waitFor(() => expect(globalThis.fetch).toHaveBeenCalledTimes(2))
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.getByText("plan.md")).toBeTruthy()
    expect(screen.queryByText(/did not load/i)).not.toBeNull()
  })

  it("file page says the file may be out of date when the read again fails", async () => {
    const page = pageOf()
    const down = server({ "/files/view": page })
    const store = draw("/files/view", {
      path: "/files/view",
      element: <FilePage />,
    })
    await screen.findByText("Plan")
    down.down = 503
    await act(async () => {
      store.dispatch(api.util.invalidateTags(["Page"]))
    })
    await waitFor(() => expect(globalThis.fetch).toHaveBeenCalledTimes(2))
    await new Promise((r) => setTimeout(r, 50))
    expect(screen.queryByText(/did not load/i)).not.toBeNull()
  })
})

describe("review 54: a choice sent as soon as it is made", () => {
  // A form turned away outright (the server answered 403) leaves its reason on the page, and the select goes on showing the
  // choice the server did not keep.
  it("shows the skills the server kept when the choice could not be sent", async () => {
    const at = "/members/agents/a1?tab=skills"
    const { findByTestId } = renderRoutes(at, membersRoute, {
      "/members": membersOf(),
      [at]: agentPageOf(),
    })
    const form = await findByTestId("skills-form")
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) =>
        init?.method === "POST"
          ? new Response("you may not give that role", { status: 403 })
          : before(path, init)
      )
    )
    const was = within(form).getByRole("combobox").textContent
    await userEvent.click(within(form).getByRole("combobox"))
    await userEvent.click(await screen.findByRole("option", { name: "Health" }))
    await screen.findByText("you may not give that role")
    expect(
      within(await findByTestId("skills-form")).getByRole("combobox")
        .textContent
    ).toBe(was)
  })
})

describe("review 54: code with Windows line ends", () => {
  // The HTML parser turns a lone CR into a line end, and the line's CR is left before the closing tag of its span: every line of
  // a file written with CRLF holds a second line end, and is drawn double spaced.
  it("draws each line of a CRLF file as one line", async () => {
    const { CodeView } = await import("@/pages/files/code-view")
    const { container } = render(<CodeView text={"a\r\nb\r\n"} language="" />)
    const lines = [...container.querySelectorAll(".ln")].map(
      (line) => line.textContent
    )
    expect(lines).toEqual(["a", "b"])
  })
})

describe("review 54: a conversation the person may not read any more", () => {
  // useData lets a page stay after a failed read unless the status is 401, 403 or 404, because the person may not see it any more.
  // The conversation page keeps the page it held for those two as well, with a notice, and the box to write to the agent.
  it("does not go on showing the conversation, or its box, once the server says no", async () => {
    vi.stubGlobal(
      "EventSource",
      class {
        addEventListener() {}
        close() {}
      }
    )
    const page = conversationOf()
    const at = page.Path
    let refused = 0
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string) => {
        const key = path.replace(/^\/app\/api/, "")
        if (key === at && refused)
          return new Response("you are not in this room", { status: refused })
        const body =
          key === at
            ? page
            : {
                Turns: page.Turns,
                Version: page.Version,
                Settings: page.Settings.Mark,
              }
        return new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      })
    )
    const store = draw(at, {
      path: "/instances/:id/threads/:thread",
      element: <ConversationPage />,
    })
    await screen.findByRole("textbox", { name: "Message Scout" })
    refused = 403
    await act(async () => {
      store.dispatch(
        api.util.invalidateTags([{ type: "Page", id: `/app/api${at}` }])
      )
    })
    await screen.findByText(/This could not be read|did not load/)
    expect(screen.queryByRole("textbox", { name: "Message Scout" })).toBeNull()
  })
})

describe("review 54: naming a folder", () => {
  // Enter makes the folder and the field stays until the answer comes: a second Enter (a held key, or a double press while the
  // server is slow) sends it again. At the top each send makes an agent, so one name makes two projects.
  it("makes one folder for a name entered twice before the first answer", async () => {
    server({ "/files": { Here: top, Back: "" } })
    const real = globalThis.fetch
    let posts = 0
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return real(path, init)
        posts += 1
        await new Promise((r) => setTimeout(r, 50))
        return new Response(JSON.stringify({ at: "p2" }), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        })
      })
    )
    draw("/files", { path: "/files", element: <FilesPage /> })
    await userEvent.click(await screen.findByTestId("new-folder"))
    const name = await screen.findByTestId("new-folder-name")
    await userEvent.type(name, "Launch two")
    fireEvent.keyDown(name, { key: "Enter" })
    fireEvent.keyDown(name, { key: "Enter" })
    await new Promise((r) => setTimeout(r, 150))
    expect(posts).toBe(1)
  })
})

describe("review 54: following a running task", () => {
  // The stream starts the task's words from their beginning on every connection, and an EventSource connects again by itself when
  // the connection drops (a sleeping laptop, a proxy's timeout, a restart). useWatch takes only its first line for the start, so
  // the words of the second connection are put after those of the first and the page shows the run's words twice.
  it("shows the words once when the stream connects again", () => {
    const sources: {
      onmessage: (event: MessageEvent<string>) => void
      onopen: (() => void) | null
    }[] = []
    vi.stubGlobal(
      "EventSource",
      class {
        onmessage: (event: MessageEvent<string>) => void = () => {}
        onopen: (() => void) | null = null
        constructor() {
          sources.push(this)
        }
        addEventListener() {}
        close() {}
      }
    )
    const { result } = renderHook(() => useWatch("t1", true, () => {}))
    const say = (line: string) =>
      act(() =>
        sources[0].onmessage(new MessageEvent("message", { data: line }))
      )
    act(() => sources[0].onopen?.())
    say("first")
    say("second")
    act(() => sources[0].onopen?.())
    say("first")
    say("second")
    expect(result.current.said).toBe("first\nsecond\n")
  })
})

describe("review 54: tokens at a glance", () => {
  it("writes 999,999 tokens as a million, not as 1000k", () => {
    expect(compact(999_999)).not.toBe("1000k")
  })
})
