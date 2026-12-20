import { fireEvent, screen, within } from "@testing-library/react"
import { beforeEach, describe, expect, it, vi } from "vitest"

import { ConversationPage } from "@/pages/conversation/conversation-page"
import { conversationOf, roomOf, turnOf } from "@/pages/conversation/fixture"
import type { ConversationData } from "@/pages/conversation/types"
import { renderPage } from "@/test/render"

const route = "/instances/:id/threads/:thread"

function draw(page: ConversationData, query = "") {
  const at = `${page.Path}${query}`
  return renderPage(at, route, <ConversationPage />, {
    [at]: page,
    [`${page.Path}/turns`]: {
      Turns: page.Turns,
      Version: page.Version,
      Settings: page.Settings.Mark,
    },
  })
}

describe("a conversation with one agent", () => {
  it("is named in full in its bar, and says what each turn said and replied", async () => {
    const page = conversationOf()
    draw(page)
    const title = await screen.findByRole("heading", {
      level: 1,
      name: page.Named,
    })
    expect(title.getAttribute("title")).toBe(page.Named)
    const turn = document.getElementById("t1")!
    expect(within(turn).getByText("Draft the policy")).toBeTruthy()
    expect(within(turn).getByText("Here it is.")).toBeTruthy()
    expect(turn.textContent).toContain("12s · $0.02")
  })

  it("says where the agent runs beside Files, in words, with the folder it works in", async () => {
    draw(conversationOf())
    const sandbox = await screen.findByRole("button", { name: "Sandboxed" })
    expect(
      screen.getByRole("link", { name: "Files" }).getAttribute("href")
    ).toBe("/instances/a/files?from=%2Finstances%2Fa%2Fthreads%2F1")
    fireEvent.click(sandbox)
    expect(
      (await screen.findByText(/Runs in its own sandbox/)).textContent
    ).toMatch(/model's key never reaches the agent/)
    expect(screen.getByText("docs")).toBeTruthy()
  })

  it("writes to the agent by name, and sends what is written", async () => {
    draw(conversationOf())
    const box = (await screen.findByRole("textbox", {
      name: "Message Scout",
    })) as HTMLTextAreaElement
    expect(box.form?.getAttribute("action")).toBe("/instances/a/threads/1/say")
    const send = screen.getByRole("button", {
      name: "Send",
    }) as HTMLButtonElement
    expect(send.disabled).toBe(true)
    fireEvent.change(box, { target: { value: "Shorter, please" } })
    expect(send.disabled).toBe(false)
  })

  it("shows a reply being written, and offers to stop it", async () => {
    draw(
      conversationOf((page) => ((page.Waiting = true), (page.Latest = "t2")))
    )
    expect(
      await screen.findByRole("region", { name: "The reply so far" })
    ).toBeTruthy()
    expect(screen.getByRole("button", { name: "Stop" })).toBeTruthy()
  })

  it("stands Stop where Send is while a reply is written, and Queue and Steer once something is typed", async () => {
    draw(
      conversationOf((page) => ((page.Waiting = true), (page.Latest = "t2")))
    )
    const box = await screen.findByTestId("message-box")
    const form = box.closest("form")!
    expect(within(form).getByRole("button", { name: "Stop" })).toBeTruthy()
    expect(within(form).queryByTestId("send")).toBeNull()
    fireEvent.change(box, { target: { value: "and keep it short" } })
    const queue = within(form).getByRole("button", {
      name: "Queue, to send when the reply ends",
    })
    const steer = within(form).getByRole("button", { name: "Steer" })
    expect(new FormData(form, queue).get("now")).toBeNull()
    expect(new FormData(form, steer).get("now")).toBe("1")
    expect(new FormData(form, steer).get("running")).toBe("t2")
    expect(steer.title).toMatch(/stop the reply/i)
    expect(within(form).queryByRole("button", { name: "Stop" })).toBeNull()
  })

  it("lists what waits for the reply above the box, each to change, send now or remove", async () => {
    draw(
      conversationOf((page) => {
        page.Waiting = true
        page.Latest = "t2"
        page.Queued = [
          { ID: "t3", Said: "then the tests", Queued: 1, Mine: true },
          { ID: "t4", Said: "and the docs", Queued: 2, Mine: false },
        ]
      })
    )
    const queued = await screen.findByRole("list", {
      name: "Messages waiting for the reply to end",
    })
    const items = within(queued).getAllByRole("listitem")
    expect(items.map((item) => item.querySelector("p")?.textContent)).toEqual([
      "then the tests",
      "and the docs",
    ])
    const first = within(items[0])
    const form = items[0].querySelector("form")!
    expect(form.getAttribute("action")).toBe(
      `${conversationOf().Path}/queued/t3`
    )
    expect(
      first
        .getByRole("button", { name: "Send now, stopping the reply" })
        .getAttribute("formaction")
    ).toBe(`${conversationOf().Path}/queued/t3/now`)
    expect(
      first.getByRole("button", { name: "Remove" }).getAttribute("formaction")
    ).toBe(`${conversationOf().Path}/queued/t3/remove`)
    expect(
      within(items[1]).queryByRole("button", { name: "Change" })
    ).toBeNull()
    fireEvent.click(first.getByRole("button", { name: "Change" }))
    const field = first.getByRole("textbox", {
      name: "Change the queued message",
    })
    expect((field as HTMLTextAreaElement).value).toBe("then the tests")
    fireEvent.change(field, { target: { value: "then only the unit tests" } })
    expect(new FormData(form).get("said")).toBe("then only the unit tests")
    fireEvent.keyDown(field, { key: "Escape" })
    expect(first.queryByRole("textbox")).toBeNull()
    expect(items[0].querySelector("p")?.textContent).toBe("then the tests")
  })

  it("says what the turn is doing now, not that it waits, once the live state says it has started", async () => {
    const page = conversationOf((page) => {
      page.Waiting = true
      page.Latest = "t2"
      page.Holding = "Waiting for this agent to finish its last message."
      page.Turns = [turnOf("t2", { Done: false, ReplyHTML: "" })]
    })
    renderPage(page.Path, route, <ConversationPage />, {
      [page.Path]: page,
      [`${page.Path}/turns`]: {
        Turns: page.Turns,
        Version: page.Version,
        Settings: page.Settings.Mark,
      },
      [`${page.Path}/live`]: {
        turn: "t2",
        items: [{ kind: "said", text: "working on it" }],
        steps: 0,
        skip: 0,
      },
    })
    const reply = await screen.findByTestId("reply")
    expect(await within(reply).findByText("Working")).toBeTruthy()
    expect(within(reply).getByText("working on it")).toBeTruthy()
    expect(within(reply).queryByText(/Waiting for this agent/)).toBeNull()
    fireEvent.change(screen.getByTestId("message-box"), {
      target: { value: "this first" },
    })
    expect(screen.getByRole("button", { name: "Steer" }).title).toMatch(
      /stop the reply/i
    )
  })

  it("says once that a reply is being written, inside the agent's own reply", async () => {
    draw(
      conversationOf((page) => {
        page.Waiting = true
        page.Latest = "t2"
        page.Turns = [turnOf("t2", { Done: false, ReplyHTML: "" })]
      })
    )
    const reply = await screen.findByTestId("reply")
    expect(
      within(reply).getByRole("region", { name: "The reply so far" })
    ).toBeTruthy()
    expect(
      screen.getAllByRole("status").filter((s) => s.textContent === "Working")
    ).toHaveLength(1)
    expect(screen.getAllByRole("button", { name: "Stop" })).toHaveLength(1)
    expect(within(reply).queryByRole("button", { name: "Stop" })).toBeNull()
  })

  it("draws the reply in the turn being written, not under a turn stopped before it began", async () => {
    draw(
      conversationOf((page) => {
        page.Waiting = true
        page.Latest = "t2"
        page.Turns = [
          turnOf("t2", { Done: false, ReplyHTML: "" }),
          turnOf("t3", { Done: true, ReplyHTML: "", Said: "stopped first" }),
        ]
      })
    )
    const replies = await screen.findAllByTestId("reply")
    expect(
      within(replies[0]).getByRole("region", { name: "The reply so far" })
    ).toBeTruthy()
    expect(
      screen.getAllByRole("region", { name: "The reply so far" })
    ).toHaveLength(1)
  })

  it("words Steer as going first when nothing replies yet", async () => {
    draw(
      conversationOf((page) => {
        page.Waiting = true
        page.Latest = "t2"
        page.Holding = "waiting for another conversation"
      })
    )
    const box = await screen.findByTestId("message-box")
    fireEvent.change(box, { target: { value: "this first" } })
    const steer = screen.getByRole("button", { name: "Steer" })
    expect(steer.title).toMatch(/nothing is replying here yet/i)
    expect(new FormData(box.closest("form")!, steer).get("running")).toBe("")
  })

  it("says so when something asked of a queued message was not done", async () => {
    draw(
      conversationOf((page) => {
        page.Waiting = true
        page.Latest = "t2"
        page.Queued = [
          { ID: "t3", Said: "then the tests", Queued: 1, Mine: true },
        ]
      })
    )
    const queued = await screen.findByRole("list", {
      name: "Messages waiting for the reply to end",
    })
    const form = queued.querySelector("form")!
    expect(new FormData(form).get("running")).toBe("t2")
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("404 page not found", { status: 404 }))
    )
    fireEvent.click(within(queued).getByRole("button", { name: "Remove" }))
    expect((await within(queued).findByRole("alert")).textContent).toMatch(
      /not done: 404 page not found/
    )
  })

  it("greets an empty conversation, and writes a starter in the box", async () => {
    draw(
      conversationOf(
        (page) => (
          (page.Turns = null),
          (page.Starters = ["Summarize the folder"])
        )
      )
    )
    expect(
      await screen.findByRole("heading", { name: "How can I help?" })
    ).toBeTruthy()
    fireEvent.click(
      screen.getByRole("button", { name: "Summarize the folder" })
    )
    expect(
      (
        screen.getByRole("textbox", {
          name: "Message Scout",
        }) as HTMLTextAreaElement
      ).value
    ).toBe("Summarize the folder")
  })
})

describe("a room", () => {
  it("offers agents first when @ is typed, and Enter chooses without sending", async () => {
    draw(roomOf())
    const box = (await screen.findByRole("combobox", {
      name: "Message the room",
    })) as HTMLTextAreaElement
    fireEvent.change(box, { target: { value: "hi @S", selectionStart: 5 } })
    const options = screen
      .getAllByRole("option")
      .map((option) => option.textContent)
    expect(options[0]).toContain("Scout")
    expect(options[1]).toContain("Sam")
    fireEvent.keyDown(box, { key: "Enter" })
    expect(box.value).toBe("hi @Scout ")
    expect(screen.queryByRole("listbox", { name: "Mention" })).toBeNull()
  })

  it("refuses a file with an @ in its name, and says why", async () => {
    draw(roomOf())
    const input = (await screen.findByLabelText(
      "Attach files"
    )) as HTMLInputElement
    fireEvent.change(input, { target: { files: [new File(["x"], "a@b.txt")] } })
    expect((await screen.findByRole("alert")).textContent).toMatch(
      /has an @ in its name/
    )
  })

  it("says whose agent replied, as the person looking reads it, and offers to stop one at work", async () => {
    draw(
      roomOf((page) => {
        page.Turns = [
          turnOf("t1", { Owner: "ada@acme.com", OwnerName: "Ada" }),
          turnOf("t2", {
            Owner: "sam@acme.com",
            OwnerName: "Sam",
            Done: false,
          }),
        ]
      })
    )
    await screen.findByText("your agent")
    expect(
      within(document.getElementById("t1")!).getByText("your agent")
    ).toBeTruthy()
    const working = document.getElementById("t2")!
    expect(within(working).getByText("Sam's agent")).toBeTruthy()
    expect(within(working).getByText("Working")).toBeTruthy()
    expect(
      within(working)
        .getByRole("button", { name: "Stop" })
        .closest("form")!
        .getAttribute("action")
    ).toBe("/jobs/t2/stop")
  })

  it("puts the box away while archived, and offers an admin to bring the room back", async () => {
    draw(roomOf((page) => (page.Settings.Archived = true)))
    expect(await screen.findByText(/This room is archived/)).toBeTruthy()
    expect(
      screen.queryByRole("combobox", { name: "Message the room" })
    ).toBeNull()
    expect(
      screen
        .getByRole("button", { name: "Unarchive" })
        .closest("form")!
        .getAttribute("action")
    ).toBe("/rooms/a/archive")
  })

  it("opens its members from the address, with why a change was refused", async () => {
    draw(
      roomOf((page) => (page.Refused = "A room keeps one admin")),
      "?members=1"
    )
    const dialog = await screen.findByRole("dialog")
    expect(
      within(dialog).getByRole("heading", { name: "Room members" })
    ).toBeTruthy()
    expect(within(dialog).getByRole("alert").textContent).toBe(
      "A room keeps one admin"
    )
    expect(within(dialog).getByText("you")).toBeTruthy()
  })
})

describe("a reply that changed files", () => {
  const changes = {
    Href: "/instances/p1/threads/1/changes/t1",
    Files: 2,
    Added: 5,
    Removed: 1,
    LeftOut: 0,
    AlsoBrought: 0,
    Unrecorded: 0,
    UnrecordedAll: false,
  }

  it("links to a reply's changes when the record holds nothing of the folder", async () => {
    const page = conversationOf()
    page.Turns = [
      turnOf("t1", {
        Changes: {
          ...changes,
          Files: 0,
          Added: 0,
          Removed: 0,
          Unrecorded: 1,
          UnrecordedAll: true,
        },
      }),
    ]
    draw(page)
    const link = await screen.findByTestId("turn-changes-link")
    expect(link.textContent).toBe("Changes not recorded")
  })

  it("links to its changes with how much it changed", async () => {
    const page = conversationOf()
    page.Turns = [turnOf("t1", { Changes: changes })]
    draw(page)
    const link = await screen.findByTestId("turn-changes-link")
    expect(link.textContent).toBe(
      "Changes in 2 files+5 lines added,−1 lines removed"
    )
    expect(link.getAttribute("href")).toBe(changes.Href)
  })

  it("opens them beside the conversation on a wide window", async () => {
    vi.spyOn(window, "matchMedia").mockImplementation(
      (query: string) =>
        ({
          matches: true,
          media: query,
          addEventListener() {},
          removeEventListener() {},
        }) as unknown as MediaQueryList
    )
    const page = conversationOf()
    page.Turns = [turnOf("t1", { Changes: changes, Said: "add a greeting" })]
    renderPage(page.Path, route, <ConversationPage />, {
      [page.Path]: page,
      [`${page.Path}/turns`]: {
        Turns: page.Turns,
        Version: page.Version,
        Settings: page.Settings.Mark,
      },
      [changes.Href]: {
        Turn: "t1",
        Said: "add a greeting",
        Conversation: page.Path,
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
        Files: 0,
        Patch: {
          Cut: false,
          Name: "diff.patch",
          Raw: "",
          Whole: "",
          Shown: "",
          Empty: false,
          Files: [],
        },
      },
    })
    fireEvent.click(await screen.findByTestId("turn-changes-link"))
    const panel = await screen.findByTestId("panel-changes")
    expect(
      await within(panel).findByText("This reply changed no files.")
    ).toBeTruthy()
    expect(
      screen.getByRole("tab", { name: "Changes: add a greeting" })
    ).toBeTruthy()
    vi.restoreAllMocks()
  })
})

describe("how much of the agent's work shows", () => {
  const working = () =>
    conversationOf((page) => {
      page.Turns = [
        turnOf("t1", {
          ReplyHTML: "<p>Looking first.</p><p>The tests pass now.</p>",
          FinalHTML: "<p>The tests pass now.</p>",
          Steps: [
            { What: "Read", Detail: "a.txt", Worked: true },
            { What: "Ran", Detail: "make test", Failed: true },
          ],
        }),
      ]
    })

  const kept = "gusto-chat-detail:ada@acme.com"

  beforeEach(() => localStorage.clear())

  it("shows every step and the whole reply at first", async () => {
    draw(working())
    const turn = await screen.findByText("Looking first.")
    expect(turn).toBeTruthy()
    expect(screen.getByText("2 steps")).toBeTruthy()
  })

  it("in Answer only shows the final words and no steps, and keeps the choice", async () => {
    draw(working())
    fireEvent.click(await screen.findByTestId("detail-menu"))
    fireEvent.click(
      await screen.findByRole("menuitemradio", { name: /Answer only/ })
    )
    expect(await screen.findByText("The tests pass now.")).toBeTruthy()
    expect(screen.queryByText("Looking first.")).toBeNull()
    expect(screen.queryByText("2 steps")).toBeNull()
    expect(localStorage.getItem(kept)).toBe("zen")
  })

  it("keeps each person's choice apart in one browser", async () => {
    localStorage.setItem("gusto-chat-detail:sam@acme.com", "zen")
    draw(working())
    expect(await screen.findByText("Looking first.")).toBeTruthy()
  })

  it("in Failed steps lists only the step that failed", async () => {
    localStorage.setItem(kept, "failed")
    draw(working())
    const disclosure = await screen.findByText("1 step failed")
    fireEvent.click(disclosure)
    expect(await screen.findByText("make test")).toBeTruthy()
    expect(screen.queryByText("a.txt")).toBeNull()
  })
})

describe("a room's running turn", () => {
  it("says only Working when steps are hidden", async () => {
    localStorage.setItem("gusto-chat-detail:ada@acme.com", "zen")
    const page = roomOf((page) => {
      page.Turns = [turnOf("t1", { Done: false, ReplyHTML: "" })]
    })
    const { asked } = renderPage(page.Path, route, <ConversationPage />, {
      [page.Path]: page,
      [`${page.Path}/turns`]: {
        Turns: page.Turns,
        Version: page.Version,
        Settings: page.Settings.Mark,
      },
      [`${page.Path}/progress`]: {
        t1: { steps: 3, what: "Ran", detail: "rm -rf build" },
      },
    })
    const reply = await screen.findByTestId("reply")
    await vi.waitFor(() => expect(asked).toContain(`${page.Path}/progress`))
    await new Promise((settle) => setTimeout(settle, 50))
    expect(within(reply).getByRole("status").textContent).toBe("Working")
    expect(screen.queryByText(/rm -rf build/)).toBeNull()
  })
})
