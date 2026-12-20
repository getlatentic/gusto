import userEvent from "@testing-library/user-event"
import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import type { ReactNode } from "react"
import { Provider } from "react-redux"
import { renderHook } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { SearchBox } from "@/components/search-box"
import { MyUsagePage } from "@/pages/usage/usage-pages"
import type { UsageData } from "@/lib/types"
import { conversationOf, turnOf } from "@/pages/conversation/fixture"
import { useRoomLive } from "@/pages/conversation/use-room-live"
import { makeStore } from "@/store"
import { roomApi } from "@/store/room-live"
import { agentPageOf, membersOf } from "@/pages/members/fixture"
import { membersRoute } from "@/pages/members/members-routes"
import { projectOf } from "@/pages/work/fixture"
import { ProjectPage } from "@/pages/work/project-page"
import { renderPage, renderRoutes } from "@/test/render"

beforeEach(() => {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
})
afterEach(() => vi.unstubAllGlobals())

const sockets: { thread: string }[] = []
vi.mock("@/lib/room-socket", () => ({
  RoomSocket: class {
    online = true
    events: { onOnline: (live: boolean) => void }
    constructor(
      place: { thread: string },
      events: { onOnline: (live: boolean) => void }
    ) {
      this.events = events
      sockets.push(place)
    }
    start() {
      this.events.onOnline(true)
    }
    seen() {}
    close() {}
    say() {
      return Promise.resolve()
    }
  },
}))

describe("review 53: search box", () => {
  // The Enter that picks an input-method candidate (isComposing, or key code 229 in Safari) is not an Enter for the page: the
  // message box, the folder field and the queued message ignore it, and the search box searches for the half-chosen word at once.
  it("does not search on the Enter that commits a composition", () => {
    const onSearch = vi.fn()
    render(<SearchBox label="Search sessions" initial="" onSearch={onSearch} />)
    const box = screen.getByRole("searchbox", { name: "Search sessions" })
    fireEvent.change(box, { target: { value: "にほ" } })
    fireEvent.keyDown(box, { key: "Enter", isComposing: true })
    fireEvent.keyDown(box, { key: "Enter", keyCode: 229 })
    expect(onSearch).not.toHaveBeenCalled()
  })
})

const usagePage = (): UsageData =>
  ({
    Base: "/usage",
    Tabs: { Summary: "/spend", Tasks: "/usage", Current: "tasks" },
    Usage: {
      Values: {},
      Everyone: false,
      Facets: {
        people: [],
        agentTypes: [],
        agents: [],
        providers: [],
        models: [],
      },
      Building: { building: false, done: 0, total: 0 },
      Figures: {
        Spent: "—",
        SpentCaption: "",
        In: "",
        Out: "",
        Cache: "",
        Unpriced: "",
        Calls: 1,
        Refused: 0,
      },
      Rows: [],
      Columns: [],
      States: [{ Label: "All", Href: "/usage", Count: "", Current: true }],
      ShowWho: false,
      Filtered: true,
      Clear: "/usage",
      Newest: "",
      Next: "",
      Export: "/api/usage.csv",
    },
  }) as unknown as UsageData

describe("review 53: usage date range", () => {
  // The calendar's range ends only when its two days differ, so a person who wants the sessions of one day, other than today,
  // has no way to say it: the day clicked once is only held, and clicked again it is let go.
  it("can pick one day other than today from the calendar", async () => {
    const { asked } = renderPage("/usage", "/usage", <MyUsagePage />, {
      "/usage": usagePage(),
    })
    fireEvent.click(await screen.findByRole("button", { name: /Any date/ }))
    await screen.findAllByRole("gridcell")
    const pick = () => {
      const cell = screen
        .getAllByRole("gridcell")
        .find((each) => within(each).queryByText("10"))!
      return {
        cell,
        button: within(cell).getByRole("button"),
      }
    }
    fireEvent.click(pick().button)
    fireEvent.click(pick().button)
    await new Promise((settle) => setTimeout(settle, 100))
    expect(asked.some((path) => path.includes("from="))).toBe(true)
  })
})

describe("review 53: a read that fails after the page was shown", () => {
  // The page is read again when the person comes back to the window. The network is not back yet and that read fails: the table
  // the person was reading is replaced by "This could not be read", though the data it was drawn from is still held.
  it("keeps what was shown when the page read again cannot be read", async () => {
    const page = usagePage()
    page.Usage!.Rows = [
      {
        ID: "chat:1",
        Title: "Draft the policy",
        Href: "/usage/chat:1",
        Record: "",
        Last: "now",
        LastFull: "now",
        Agent: "Nova",
        Engine: "Codex",
        Harness: "codex",
        Mark: "",
        MarkDark: "",
        Asked: "Ada",
        Owner: "Ada",
        Models: "m",
        Cost: "$1",
        Unpriced: "",
        Turns: 1,
      },
    ]
    page.Usage!.Columns = [
      { Label: "Conversation", Href: "", Sorted: "", Num: false },
    ]
    renderPage("/usage", "/usage", <MyUsagePage />, { "/usage": page })
    await screen.findByTestId("usage-table")
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new TypeError("Failed to fetch")
      })
    )
    act(() => {
      window.dispatchEvent(new Event("focus"))
    })
    await new Promise((settle) => setTimeout(settle, 100))
    expect(screen.queryByText(/could not be read/)).toBeNull()
    expect(screen.queryByTestId("usage-table")).not.toBeNull()
  })
})

describe("review 53: a conversation's socket and the room's state", () => {
  // The room says it is live because another conversation of it is, and this conversation's socket is not made until its turns
  // are read. Until then the box sends over the room's socket, finds none for this conversation, and the person is told that
  // what they wrote was not sent, though the form could have sent it.
  it("sends in a conversation whose turns are still being read, when another conversation of its room is live", async () => {
    const stream = { Path: "/live?room=r", Seq: 3, Epoch: "e" }
    const turns = (thread: string) => ({
      path: `/instances/r/threads/${thread}`,
      room: "r",
      thread,
      me: "ada@acme.com",
      stream,
      live: { Path: "/live?room=r" },
      settings: "s",
    })
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string) =>
        String(path).includes("/threads/2/")
          ? new Promise<Response>(() => {})
          : new Response(
              JSON.stringify({
                Turns: [turnOf("t1")],
                Version: "v1",
                Settings: "s",
              })
            )
      )
    )
    const store = makeStore()
    await store.dispatch(roomApi.endpoints.turns.initiate(turns("1")))
    await waitFor(() =>
      expect(store.getState().rooms.r?.connection).toBe("live")
    )
    const page = conversationOf((each) => {
      each.Instance.ID = "r"
      each.Thread.ID = "2"
      each.Path = "/instances/r/threads/2"
      each.Stream = stream
      each.Live = { Path: "/live?room=r" }
    })
    const wrap = ({ children }: { children: ReactNode }) => (
      <Provider store={store}>{children}</Provider>
    )
    const { result } = renderHook(() => useRoomLive(page), { wrapper: wrap })
    const worked = await result.current.say("hello").then(
      () => true,
      () => false
    )
    expect(result.current.online && !worked).toBe(false)
  })
})

describe("review 53: a choice sent as soon as it is made", () => {
  // The server refuses the change and sends the person back to the page with why. The page is read again and holds the value it
  // held before; the select's key is that value, so it is not drawn anew, and it goes on saying the choice that was refused.
  it("shows the skills the server kept when it refused the one chosen", async () => {
    const at = "/members/agents/a1?tab=skills"
    const refused = `${at}&refused=${encodeURIComponent("that role is not allowed")}`
    const { findByTestId } = renderRoutes(at, membersRoute, {
      "/members": membersOf(),
      [at]: agentPageOf(),
      [refused]: agentPageOf((page) => {
        page.Refused = "that role is not allowed"
      }),
    })
    const form = await findByTestId("skills-form")
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          const answer = new Response("", { status: 200 })
          Object.defineProperty(answer, "url", {
            value: new URL(refused, location.origin).href.replace(
              "/app/api",
              ""
            ),
          })
          return answer
        }
        return before(path, init)
      })
    )
    await userEvent.click(within(form).getByRole("combobox"))
    await userEvent.click(await screen.findByRole("option", { name: "Health" }))
    await screen.findByText("that role is not allowed")
    expect(
      within(await findByTestId("skills-form")).getByRole("combobox")
        .textContent
    ).not.toMatch(/Health/)
  })
})

describe("review 53: adding a routine", () => {
  // The routine is kept and the page is read again: the list has it. The form it was added with is still open, with the title,
  // the time and the question in it, so the next press of Add it makes the same routine twice.
  it("empties the form once the routine was added", async () => {
    renderPage("/instances/atlas-1", "/instances/:id", <ProjectPage />, {
      "/instances/atlas-1": projectOf(),
    })
    const before = globalThis.fetch
    let posted = false
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          posted = true
          const answer = new Response("", { status: 200 })
          Object.defineProperty(answer, "url", {
            value: new URL("/instances/atlas-1#routines", location.origin).href,
          })
          return answer
        }
        return before(path, init)
      })
    )
    const routines = await screen.findByTestId("routines")
    fireEvent.click(
      within(routines).getByRole("button", { name: "Add a routine" })
    )
    const form = (
      within(routines).getByRole("button", {
        name: "Add it",
      }) as HTMLButtonElement
    ).form!
    fireEvent.change(form.querySelector('[name="title"]')!, {
      target: { value: "Morning summary" },
    })
    fireEvent.change(form.querySelector('[name="prompt"]')!, {
      target: { value: "What changed?" },
    })
    fireEvent.change(form.querySelector('[name="every"]')!, {
      target: { value: "6" },
    })
    fireEvent.click(within(routines).getByRole("button", { name: "Add it" }))
    await new Promise((settle) => setTimeout(settle, 150))
    expect(posted).toBe(true)
    expect(
      (form.querySelector('[name="title"]') as HTMLInputElement).value
    ).toBe("")
  })
})
