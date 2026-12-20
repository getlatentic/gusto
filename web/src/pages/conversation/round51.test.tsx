import { Link } from "react-router"
import { usePanelWidth } from "@/components/panel-resize"
import { filePanel } from "@/domain/panel-width"
import { askingAt } from "@/domain/mentions"
import userEvent from "@testing-library/user-event"
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, roomOf, turnOf } from "@/pages/conversation/fixture"
import type { ConversationData } from "@/pages/conversation/types"
import { MyUsagePage } from "@/pages/usage/usage-pages"
import { renderPage } from "@/test/render"
import { NewFolderField } from "@/components/new-folder-field"
import { startExplorer, type ShownFolders } from "@/domain/folders"
import { FolderDialog } from "@/pages/chat/folder-dialog"
import { FolderList } from "@/pages/files/folder-list"
import { MentionBox } from "@/pages/conversation/mention-box"

beforeEach(() => {
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    }
  )
})

const route = "/instances/:id/threads/:thread"

function draw(page: ConversationData) {
  return renderPage(page.Path, route, <ConversationPage />, {
    [page.Path]: page,
    [`${page.Path}/turns`]: {
      Turns: page.Turns,
      Version: page.Version,
      Settings: page.Settings.Mark,
    },
  })
}

// failPage makes every later read of the conversation's page answer with the status.
function failPage(page: ConversationData, status: number, words: string) {
  const before = globalThis.fetch
  const fetcher = vi.fn(async (path: string, init?: RequestInit) =>
    String(path) === `/app/api${page.Path}`
      ? new Response(words, { status })
      : before(path, init)
  )
  vi.stubGlobal("fetch", fetcher)
  return fetcher
}

describe("review 51: the conversation page", () => {
  // The person comes back to the window and the conversation is read again; the read fails. The old page stays, and nothing on
  // it says that it could not be refreshed, so it may be shown for as long as the server stays down (or the person's access was
  // taken away: a 403 keeps the page of a room they may no longer see) as if it were current.
  // A 403 is the server saying no, and the page is then not kept: see review 54.
  it.each([[503, "busy"]])(
    "says when the conversation could not be read again (%i)",
    async (status, words) => {
      const page = conversationOf()
      draw(page)
      await screen.findByTestId("message-box")
      const fetcher = failPage(page, status, words)
      await act(async () => {
        window.dispatchEvent(new Event("focus"))
        await vi.waitFor(() => expect(fetcher).toHaveBeenCalled())
        await new Promise((settle) => setTimeout(settle, 100))
      })
      expect(screen.queryByTestId("message-box")).not.toBeNull()
      expect(document.body.textContent).toMatch(
        /could not|couldn't|out of date|not up to date|try again|offline|not .*current/i
      )
    }
  )

  // Stop, in a conversation with one agent, is sent by a button of the box; when the server refuses it, the button only reads the
  // page again, so the person who pressed Stop is told nothing and the reply goes on.
  it("tells the person when Stop was refused", async () => {
    const page = conversationOf((now) => {
      now.Waiting = true
      now.Latest = "t2"
    })
    draw(page)
    const stop = await screen.findByRole("button", { name: "Stop" })
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) =>
        init?.method === "POST"
          ? new Response("that reply has ended", { status: 409 })
          : before(path, init)
      )
    )
    await act(async () => {
      fireEvent.click(stop)
      await new Promise((settle) => setTimeout(settle, 100))
    })
    expect(document.body.textContent).toMatch(
      /that reply has ended|not stopped|could not stop/i
    )
  })

  // A reply that has been written for ten minutes is opened: the clock says how long the page has been open, not how long the reply
  // has run, though the turn carries when it started.
  it("counts a running reply from when it started", async () => {
    const page = conversationOf((now) => {
      now.Waiting = true
      now.Latest = "t2"
      now.Turns = [
        turnOf("t2", {
          Done: false,
          ReplyHTML: "",
          Started: Math.floor(Date.now() / 1000) - 600,
        }),
      ]
    })
    draw(page)
    const reply = await screen.findByRole("region", {
      name: "The reply so far",
    })
    await waitFor(() => expect(within(reply).getByRole("status")).toBeTruthy())
    expect(reply.textContent).toMatch(/10m/)
  })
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

function drawDialog(data: Record<string, unknown>, onChoose = vi.fn()) {
  renderPage(
    "/chat",
    "/chat",
    <FolderDialog
      open
      start=""
      harness=""
      onClose={vi.fn()}
      onChoose={onChoose}
    />,
    data
  )
  return onChoose
}

describe("review 51: the folder chooser", () => {
  // A folder listing is cut at 1000 files, but the note counts the files that match the filter, so a filter that matches nothing
  // says "Only the first 0 files, by name, are listed" under "Nothing here matches".
  it("does not count the files that match the filter as the files listed (dialog)", async () => {
    const many = placeOf("p1", "Launch", {
      files: [{ name: "a.txt", size: 1, modified: 1 }],
      filesCut: true,
    })
    drawDialog({ "/chat/folders?at=": many, "/chat/folders?at=p1": many })
    fireEvent.change(await screen.findByLabelText("Filter this folder"), {
      target: { value: "zzz" },
    })
    await screen.findByText("Nothing here matches.")
    expect(document.body.textContent).not.toMatch(/first 0 files/)
  })

  it("does not count the files that match the filter as the files listed (Files page)", () => {
    const many = placeOf("p1", "Launch", {
      files: [{ name: "a.txt", size: 1, modified: 1 }],
      filesCut: true,
    })
    renderPage(
      "/files?at=p1",
      "/files",
      <FolderList
        shown={many}
        state={{ ...startExplorer("p1"), filter: "zzz" }}
        onMake={vi.fn()}
        onStopMaking={vi.fn()}
      />,
      {}
    )
    expect(document.body.textContent).not.toMatch(/first 0 files/)
  })

  // A place that cannot be read replaces the whole chooser by one line: Back, Up, the projects and Cancel are gone with the
  // toolbar, so the person is stranded there with only the dialog's own close.
  it("keeps a way back from a place that could not be read", async () => {
    drawDialog({ "/chat/folders?at=": topOf })
    fireEvent.doubleClick(await screen.findByRole("option", { name: /Launch/ }))
    await screen.findByText("The folders could not be read.")
    expect(
      screen.queryByRole("button", { name: "Back" }) ??
        screen.queryByRole("button", { name: "Cancel" })
    ).not.toBeNull()
  })

  // Choose reads the place again; when that read fails the button does nothing and says nothing.
  it("says when the folder chosen could not be read", async () => {
    const onChoose = drawDialog({ "/chat/folders?at=": topOf })
    fireEvent.click(await screen.findByRole("option", { name: /Launch/ }))
    fireEvent.click(screen.getByTestId("choose-folder"))
    await new Promise((settle) => setTimeout(settle, 100))
    expect(onChoose).not.toHaveBeenCalled()
    expect(document.body.textContent).toMatch(/could not|try again/i)
  })

  // A folder is made, and before the server answers the person opens another project. The answer selects the new folder in a
  // place it is not in, so the footer names the place on show while Choose takes the folder made elsewhere.
  it("names what Choose will choose after a folder made elsewhere is selected", async () => {
    const other = placeOf("p2", "Other")
    const made = placeOf("p3", "Made")
    const onChoose = drawDialog({
      "/chat/folders?at=": topOf,
      "/chat/folders?at=p2": other,
      "/chat/folders?at=p3": made,
    })
    fireEvent.click(await screen.findByTestId("new-folder"))
    const before = globalThis.fetch
    let answer!: () => void
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) =>
        init?.method === "POST"
          ? new Promise<Response>((resolve) => {
              answer = () =>
                resolve(
                  new Response(JSON.stringify({ at: "p3" }), { status: 200 })
                )
            })
          : before(path, init)
      )
    )
    const name = screen.getByTestId("new-folder-name")
    fireEvent.change(name, { target: { value: "Made" } })
    fireEvent.keyDown(name, { key: "Enter" })
    fireEvent.click(screen.getByRole("button", { name: "Other" }))
    await screen.findByLabelText("Where this is")
    await waitFor(() =>
      expect(screen.getAllByText("Other").length).toBeGreaterThan(0)
    )
    await act(async () => {
      answer()
      await new Promise((settle) => setTimeout(settle, 100))
    })
    const footer = document.body.textContent?.match(
      /Work in ([A-Za-z ]+?)(Cancel|Choose)/
    )
    fireEvent.click(screen.getByTestId("choose-folder"))
    await waitFor(() => expect(onChoose).toHaveBeenCalled())
    const chosen = onChoose.mock.calls[0][0] as ShownFolders
    expect(footer?.[1]).toBe(chosen.crumbs[chosen.crumbs.length - 1].name)
  })

  // Enter that confirms what an input method has composed is not Enter.
  it("does not make a folder when Enter only confirms a composition", () => {
    const onMake = vi.fn()
    renderPage(
      "/chat",
      "/chat",
      <NewFolderField
        top={false}
        problem=""
        onMake={onMake}
        onCancel={vi.fn()}
      />,
      {}
    )
    const field = screen.getByTestId("new-folder-name")
    fireEvent.change(field, { target: { value: "ふぉ" } })
    fireEvent.keyDown(field, { key: "Enter", isComposing: true })
    expect(onMake).not.toHaveBeenCalled()
  })

  it("does not choose a mention when Enter only confirms a composition", () => {
    const written = vi.fn()
    const box = { current: null as HTMLTextAreaElement | null }
    function Box() {
      return (
        <MentionBox
          box={box}
          everyone={[
            {
              name: "Scout",
              role: "",
              owner: "",
              agent: true,
              icon: "",
              short: "",
            },
          ]}
          label="Message the room"
          placeholder=""
          text="@sc"
          onWrite={written}
        />
      )
    }
    renderPage("/chat", "/chat", <Box />, {})
    const area = screen.getByTestId("message-box") as HTMLTextAreaElement
    area.setSelectionRange(3, 3)
    fireEvent.click(area)
    expect(screen.queryByTestId("mention-menu")).not.toBeNull()
    fireEvent.keyDown(area, { key: "Enter", isComposing: true })
    expect(written).not.toHaveBeenCalled()
  })
})

function drawRoom(page: ConversationData, query: string, more = {}) {
  const at = `${page.Path}${query}`
  return renderPage(at, route, <ConversationPage />, {
    [at]: page,
    [`${page.Path}/turns`]: {
      Turns: page.Turns,
      Version: page.Version,
      Settings: page.Settings.Mark,
    },
    ...more,
  })
}

describe("review 51: the room's dialogs", () => {
  // The agent list is narrowed by hiding rows, and a hidden row's checkbox is still in the form: an agent ticked before the filter
  // was typed is added with the others, though the person can no longer see that it is ticked.
  it("does not add an agent the filter has hidden", async () => {
    const agent = (ID: string, Name: string) => ({
      ID,
      Name,
      Harness: "codex",
      Mark: "",
      MarkDark: "",
      Engine: "Codex",
      Specialty: "",
    })
    const page = roomOf((now) => {
      now.Members = {
        ...now.Members!,
        Addable: [agent("a1", "Alpha"), agent("b1", "Bravo")],
      }
    })
    drawRoom(page, "?add=1")
    const dialog = await screen.findByTestId("add-dialog")
    fireEvent.click(within(dialog).getByRole("checkbox", { name: /Alpha/ }))
    fireEvent.change(within(dialog).getByLabelText("Search agents"), {
      target: { value: "Bravo" },
    })
    const form = dialog.querySelector("form")!
    const sent = (new FormData(form).getAll("agent") as string[]).filter(
      (id) => {
        const box = form.querySelector(`input[name="agent"][value="${id}"]`)
        return box?.closest("[hidden]")
      }
    )
    expect(sent).toEqual([])
  })

  // The role is changed and the server refuses; the page is read again with the person's role as it is, but the choice keeps what
  // was picked, so the dialog says Member for someone the server still has as Admin.
  it("shows the role the server has after it refused a change", async () => {
    const page = roomOf((now) => {
      now.Members = {
        ...now.Members!,
        People: [
          { Who: "bob@acme.com", Name: "Bob", Role: "admin", Me: false },
        ],
      }
    })
    const refused = { ...page, Refused: "A room keeps one admin" }
    drawRoom(page, "?members=1", {
      [`${page.Path}?members=1&refused=x`]: refused,
    })
    const dialog = await screen.findByTestId("members-dialog")
    const before = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method !== "POST") return before(path, init)
        const answer = new Response("", { status: 200 })
        Object.defineProperty(answer, "url", {
          value: new URL(`${page.Path}?members=1&refused=x`, location.origin)
            .href,
        })
        return answer
      })
    )
    await userEvent.click(within(dialog).getByTestId("room-role"))
    await userEvent.click(await screen.findByRole("option", { name: "Member" }))
    await screen.findByText("A room keeps one admin")
    await new Promise((settle) => setTimeout(settle, 100))
    // The page is drawn again at the address the server sent the person to, so the dialog on show is a new one.
    expect(
      within(screen.getByTestId("members-dialog")).getByTestId("room-role")
        .textContent
    ).toMatch(/^Admin/)
  })
})

describe("review 51: search and the live store", () => {
  // A search is sent once the person pauses, and the page is then drawn again with the search in its address; the toolbar is
  // keyed by the address, so it is drawn anew and the box the person is typing in loses focus (and any letters typed while the
  // answer was on its way).
  it("keeps the focus in the search box when the results arrive", async () => {
    const base = {
      Base: "/usage",
      Tabs: { Summary: "/spend", Tasks: "/usage", Current: "tasks" },
      Mine: { Set: false, Passed: false, Limit: 0, Spent: 0 },
      Usage: {
        Values: {} as Record<string, string[]>,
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
          Spent: "$0",
          SpentCaption: "",
          In: "0",
          Out: "0",
          Cache: "0%",
          Unpriced: "",
          Calls: 0,
          Refused: 0,
        },
        Rows: [
          {
            ID: "chat:1",
            Title: "Draft the policy",
            Href: "/usage/chat:1",
            Record: "/jobs/t1",
            Last: "15 Nov 03:24",
            LastFull: "2026-11-15 03:24:29 CET",
            Agent: "Nova",
            Engine: "Codex",
            Harness: "codex",
            Mark: "",
            MarkDark: "",
            Asked: "Ada",
            Owner: "Ada",
            Models: "m",
            Cost: "no price",
            Unpriced: "",
            Turns: 1,
          },
        ],
        Columns: [
          { Label: "Conversation", Href: "", Sorted: "", Num: false },
          { Label: "Cost", Href: "", Sorted: "", Num: true },
        ],
        States: [],
        ShowWho: false,
        Filtered: false,
        Clear: "/usage",
        Newest: "",
        Next: "",
        Export: "",
      },
    }
    const searched = {
      ...base,
      Usage: { ...base.Usage, Values: { q: ["fo"] }, Filtered: true },
    }
    renderPage("/usage", "/usage", <MyUsagePage />, {
      "/usage": base,
      "/usage?q=fo": searched,
    })
    const box = (await screen.findByRole("searchbox")) as HTMLInputElement
    box.focus()
    fireEvent.change(box, { target: { value: "fo" } })
    await waitFor(
      () =>
        expect(globalThis.fetch).toHaveBeenCalledWith(
          "/app/api/usage?q=fo",
          expect.anything()
        ),
      { timeout: 3000 }
    )
    await new Promise((settle) => setTimeout(settle, 200))
    expect(document.activeElement).toBe(screen.getByRole("searchbox"))
  })
})

describe("review 51: moving between conversations", () => {
  // The next conversation is being read; what is on the screen is still the last one, under the new address, with its box. The
  // person sees a conversation the side list does not show as open and can send to it.
  it("does not show the last conversation's box while the next one is read", async () => {
    const first = conversationOf()
    const next = `/instances/a/threads/2`
    const before = renderPage(
      first.Path,
      route,
      <>
        <Link to={next}>next conversation</Link>
        <ConversationPage />
      </>,
      {
        [first.Path]: first,
        [`${first.Path}/turns`]: {
          Turns: first.Turns,
          Version: first.Version,
          Settings: first.Settings.Mark,
        },
      }
    )
    expect(before).toBeTruthy()
    await screen.findByTestId("message-box")
    const held = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn((path: string, init?: RequestInit) =>
        String(path).startsWith(`/app/api${next}`)
          ? new Promise<Response>(() => {})
          : held(path, init)
      )
    )
    fireEvent.click(screen.getByText("next conversation"))
    await new Promise((settle) => setTimeout(settle, 100))
    const box = screen.queryByTestId(
      "message-box"
    ) as HTMLTextAreaElement | null
    expect(box?.form?.getAttribute("action") ?? null).toBeNull()
  })
})

function Panel() {
  const { width } = usePanelWidth("review51-w", filePanel, "left", () => 0)
  return <output data-testid="width">{width}</output>
}

describe("review 51: widths and mentions", () => {
  afterEach(() => {
    localStorage.clear()
    vi.unstubAllGlobals()
  })

  // A width kept on a larger screen is used as it was read: the panel is said never to take more than its share of the window,
  // but the share is only applied once the divider is moved, so a kept 60rem opens 60rem wide in a window 75rem wide.
  it("opens a panel no wider than its share of the window", () => {
    localStorage.setItem("review51-w", "60")
    vi.stubGlobal("innerWidth", 1200)
    renderPage("/x", "/x", <Panel />, {})
    const rem = Number(screen.getByTestId("width").textContent)
    expect(rem).toBeLessThanOrEqual((1200 / 16) * filePanel.share)
  })

  it("keeps a width inside its bounds when what was kept is outside them", () => {
    localStorage.setItem("review51-w", "0")
    renderPage("/x", "/x", <Panel />, {})
    expect(
      Number(screen.getByTestId("width").textContent)
    ).toBeGreaterThanOrEqual(filePanel.least)
  })

  // An @ after a letter is an address, not a mention: "jose@s" asks for no one, and so does "josé@s", but the test for the word
  // before the @ is ASCII only, so an accented name before it opens the menu, and Enter then chooses a mention instead of sending.
  it("does not ask for a mention after an accented letter", () => {
    expect(askingAt("jose@s", 6)).toBeUndefined()
    expect(askingAt("josé@s", 6)).toBeUndefined()
  })
})
