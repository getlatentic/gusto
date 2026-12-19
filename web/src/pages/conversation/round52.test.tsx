import userEvent from "@testing-library/user-event"
import type { ReactNode } from "react"
import { Provider } from "react-redux"
import {
  act,
  fireEvent,
  render,
  renderHook,
  screen,
  waitFor,
  within,
} from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { Composer } from "@/components/chat/composer"
import { NewFolderField } from "@/components/new-folder-field"
import type { ShownFolders } from "@/domain/folders"
import { FolderDialog } from "@/pages/chat/folder-dialog"
import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, roomOf, turnOf } from "@/pages/conversation/fixture"
import type { ConversationData } from "@/pages/conversation/types"
import { useRoomLive } from "@/pages/conversation/use-room-live"
import { renderPage } from "@/test/render"
import { makeStore } from "@/store"
import { roomApi, type RoomArg } from "@/store/room-live"

const made: { thread: string; said: string[] }[] = []
vi.mock("@/lib/room-socket", () => ({
  RoomSocket: class {
    online = true
    mine: { thread: string; said: string[] }
    constructor(place: { thread: string }) {
      this.mine = { thread: place.thread, said: [] }
      made.push(this.mine)
    }
    start() {}
    seen() {}
    close() {}
    say(text: string) {
      this.mine.said.push(text)
      return Promise.resolve()
    }
  },
}))

beforeEach(() => {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
})

afterEach(() => {
  made.length = 0
  vi.unstubAllGlobals()
})

const placeOf = (
  at: string,
  name: string,
  more: Partial<ShownFolders> = {}
): ShownFolders => ({
  at,
  crumbs: [
    { name: "Your cloud computer", at: "" },
    ...(at ? [{ name, at }] : []),
  ],
  folders: [],
  files: [],
  ...more,
})

const topOf = placeOf("", "", {
  folders: [
    { name: "Launch", at: "p1", modified: 1 },
    { name: "Other", at: "p2", modified: 1 },
  ],
})

function drawDialog(data: Record<string, unknown>, start = "") {
  return renderPage(
    "/chat",
    "/chat",
    <FolderDialog
      open
      start={start}
      harness=""
      onClose={vi.fn()}
      onChoose={vi.fn()}
    />,
    data
  )
}

describe("review 52: the live store", () => {
  // The room keeps one socket by room, the latest opened, and it is bound to the thread it was opened for. Two conversations of a
  // room are read one after the other, and the person goes back to the first within the minute its data is kept: it is not read
  // again, so no socket is made for it, and what the person says there goes over the second conversation's socket, to the
  // second conversation.
  it("says what is written in a conversation in that conversation, after another of the room was read", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              Turns: [turnOf("t1")],
              Version: "v1",
              Settings: "s",
            })
          )
      )
    )
    const store = makeStore()
    const arg = (thread: string): RoomArg => ({
      path: `/instances/r/threads/${thread}`,
      room: "r",
      thread,
      me: "ada@acme.com",
      stream: { Path: "/live?room=r", Seq: 3, Epoch: "e" },
      live: { Path: "/live?room=r" },
      settings: "s",
    })
    const first = store.dispatch(roomApi.endpoints.turns.initiate(arg("1")))
    await first
    await waitFor(() => expect(made).toHaveLength(1))
    const second = store.dispatch(roomApi.endpoints.turns.initiate(arg("2")))
    await second
    await waitFor(() => expect(made).toHaveLength(2))
    second.unsubscribe()
    const page = conversationOf((each) => {
      each.Instance.ID = "r"
      each.Thread.ID = "1"
      each.Path = "/instances/r/threads/1"
      each.Stream = { Path: "/live?room=r", Seq: 3, Epoch: "e" }
    })
    const wrap = ({ children }: { children: ReactNode }) => (
      <Provider store={store}>{children}</Provider>
    )
    const { result } = renderHook(() => useRoomLive(page), { wrapper: wrap })
    await act(async () => {
      await result.current.say("hello")
    })
    const said = made.filter((socket) => socket.said.length > 0)
    expect(said.map((socket) => socket.thread)).toEqual(["1"])
  })
})

describe("review 52: Enter that ends a composition", () => {
  // Safari ends a composition with a keydown whose isComposing is already false and whose keyCode is 229. The message box
  // reads isComposing alone, so the Enter that chooses a candidate sends the message.
  it("does not send the message on the Enter that commits a composition (keyCode 229)", () => {
    const sent = vi.fn((event: { preventDefault: () => void }) =>
      event.preventDefault()
    )
    render(
      <form onSubmit={sent}>
        <Composer
          label="Message"
          placeholder=""
          canSend
          text="にほん"
          onWrite={() => {}}
        />
      </form>
    )
    fireEvent.keyDown(screen.getByRole("textbox", { name: "Message" }), {
      key: "Enter",
      keyCode: 229,
    })
    expect(sent).not.toHaveBeenCalled()
  })

  // The same for the new folder's name: the folder is made with the half-written word.
  it("does not make the folder on the Enter that commits a composition (keyCode 229)", () => {
    const onMake = vi.fn()
    render(
      <NewFolderField
        top={false}
        problem=""
        onMake={onMake}
        onCancel={() => {}}
      />
    )
    const field = screen.getByLabelText("Name of the new folder")
    fireEvent.change(field, { target: { value: "にほん" } })
    fireEvent.keyDown(field, { key: "Enter", keyCode: 229 })
    expect(onMake).not.toHaveBeenCalled()
  })
})

describe("review 52: the folder chooser", () => {
  // At the top, where the projects are the place that could not be read, "Go to the projects" opens the place already open: the
  // explorer's state does not change, nothing is asked again, and there is no other way to try again.
  it("offers a way to read the projects again when the projects could not be read", async () => {
    const { asked } = drawDialog({})
    await screen.findByText("The folders could not be read.")
    const before = asked.length
    fireEvent.click(
      screen.getByRole("button", { name: /Go to the projects|Try again/ })
    )
    await new Promise((settle) => setTimeout(settle, 100))
    expect(asked.length).toBeGreaterThan(before)
  })

  // Choose could not read the folder selected, and says so. The person selects another folder, which can be read, and the line
  // about the first is still under the list, above a Choose that works.
  it("takes back what it said of a folder that could not be read when another folder is selected", async () => {
    drawDialog({
      "/chat/folders?at=": topOf,
      "/chat/folders?at=p2": placeOf("p2", "Other"),
    })
    fireEvent.click(await screen.findByRole("option", { name: /Launch/ }))
    fireEvent.click(screen.getByTestId("choose-folder"))
    await screen.findByRole("alert")
    fireEvent.click(screen.getByRole("option", { name: /Other/ }))
    await new Promise((settle) => setTimeout(settle, 50))
    expect(screen.queryByRole("alert")).toBeNull()
  })
})

describe("review 52: the queued message being changed", () => {
  // Escape in a composition cancels the composition, not the change: the page's other Escape handler (the comment box) checks
  // isComposing, and this one throws away what was written in the queued message.
  it("keeps the words being changed when Escape ends a composition", async () => {
    const page = conversationOf((each) => {
      each.Waiting = true
      each.Latest = "t2"
      each.Queued = [
        { ID: "t3", Said: "then the tests", Queued: 1, Mine: true },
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
    fireEvent.click(await screen.findByRole("button", { name: "Change" }))
    const field = screen.getByRole("textbox", {
      name: "Change the queued message",
    })
    fireEvent.keyDown(field, { key: "Escape", isComposing: true })
    expect(
      screen.queryByRole("textbox", { name: "Change the queued message" })
    ).not.toBeNull()
  })
})

function drawRoom(page: ConversationData, query: string, more = {}) {
  const at = `${page.Path}${query}`
  return renderPage(
    at,
    "/instances/:id/threads/:thread",
    <ConversationPage />,
    {
      [at]: page,
      [`${page.Path}/turns`]: {
        Turns: page.Turns,
        Version: page.Version,
        Settings: page.Settings.Mark,
      },
      ...more,
    }
  )
}

const agentOf = (ID: string, Name: string) => ({
  ID,
  Name,
  Harness: "codex",
  Mark: "",
  MarkDark: "",
  Engine: "Codex",
  Specialty: "",
})

describe("review 52: the room's dialogs", () => {
  // An agent ticked and then hidden by the filter is not sent (the box is disabled), and nothing tells the person: Add goes with
  // the agents they can see and the room gets fewer than they ticked.
  it("tells the person that an agent they ticked is not added because the filter hides it", async () => {
    const page = roomOf((now) => {
      now.Members = {
        ...now.Members!,
        Addable: [agentOf("a1", "Alpha"), agentOf("b1", "Bravo")],
      }
    })
    drawRoom(page, "?add=1")
    const dialog = await screen.findByTestId("add-dialog")
    fireEvent.click(within(dialog).getByRole("checkbox", { name: /Alpha/ }))
    fireEvent.change(within(dialog).getByLabelText("Search agents"), {
      target: { value: "Bravo" },
    })
    const form = dialog.querySelector("form")!
    const sent = new FormData(form).getAll("agent")
    const told = /ticked|selected|hidden|not added/i.test(
      dialog.textContent ?? ""
    )
    expect(sent.includes("a1") || told).toBe(true)
  })

  // The role is changed and the server accepts it. The choice goes back to what the page has as soon as the answer is in, and the
  // page is read again after it, so for the length of that read the dialog says the old role for the person just changed.
  it("does not show the old role between the answer and the page read again", async () => {
    const page = roomOf((now) => {
      now.Members = {
        ...now.Members!,
        People: [
          { Who: "bob@acme.com", Name: "Bob", Role: "admin", Me: false },
        ],
      }
    })
    const changed = {
      ...page,
      Members: {
        ...page.Members!,
        People: [
          { Who: "bob@acme.com", Name: "Bob", Role: "member", Me: false },
        ],
      },
    }
    drawRoom(page, "?members=1")
    const dialog = await screen.findByTestId("members-dialog")
    const before = globalThis.fetch
    let posted = false
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          posted = true
          const answer = new Response("", { status: 200 })
          Object.defineProperty(answer, "url", {
            value: new URL(`${page.Path}?members=1`, location.origin).href,
          })
          return answer
        }
        if (posted && String(path) === `/app/api${page.Path}?members=1`) {
          await new Promise((settle) => setTimeout(settle, 400))
          return new Response(JSON.stringify(changed), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          })
        }
        return before(path, init)
      })
    )
    await userEvent.click(within(dialog).getByTestId("room-role"))
    await userEvent.click(await screen.findByRole("option", { name: "Member" }))
    await waitFor(() => expect(posted).toBe(true))
    await new Promise((settle) => setTimeout(settle, 150))
    expect(within(dialog).getByTestId("room-role").textContent).not.toMatch(
      /^Admin/
    )
  })
})

describe("review 52: the reply being written", () => {
  // The turn just sent is not among the page's turns yet, so the last turn is the one before it. Its start is passed as when this
  // reply began, and the clock opens at the time since the earlier turn began.
  it("counts a reply that is not in a turn yet from now, not from the start of the turn before", async () => {
    const tenMinutesAgo = Math.floor(Date.now() / 1000) - 600
    const page = conversationOf((each) => {
      each.Waiting = true
      each.Latest = "t2"
      each.Turns = [turnOf("t1", { Started: tenMinutesAgo })]
    })
    drawRoom(page, "")
    const reply = await screen.findByRole("region", {
      name: "The reply so far",
    })
    expect(reply.textContent).not.toMatch(/\d+m \d\ds/)
  })
})
