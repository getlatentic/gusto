import { act, fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { RequestsPage } from "@/pages/admin/requests"
import { renderPage } from "@/test/render"
import type { RequestRow, RequestsData } from "@/lib/types"

// Stream is the server's word that calls were written, as the page's EventSource.
class Stream {
  static opened: Stream[] = []
  url: string
  closed = false
  private written: (() => void)[] = []
  constructor(url: string) {
    this.url = url
    Stream.opened.push(this)
  }
  addEventListener(name: string, listener: () => void) {
    if (name === "written") this.written.push(listener)
  }
  close() {
    this.closed = true
  }
  write() {
    for (const listener of this.written) listener()
  }
}

const failed: RequestRow = {
  ID: "t-cut:3",
  At: "8 Dec 06:40:01",
  AtFull: "2026-12-08 06:40:01 CET",
  Outcome: "failed",
  Status: 0,
  Line: 3,
  Person: "Ada",
  Agent: "Nova",
  Engine: "Codex",
  Mark: "",
  MarkDark: "",
  Title: "Draft the policy",
  Session: "room:1",
  SessionHref: "/admin/usage/room:1",
  Record: "/jobs/t-cut",
  Model: "gpt-5",
  Provider: "openai",
  Key: "team-key",
  Translated: "",
  In: "—",
  Out: "—",
  Cached: "—",
  Cost: "no price",
  Took: "30.0 s",
  Unpriced: true,
  Cause: "The call never got an answer from the provider.",
  Error: "read: connection reset by peer",
  Refused: "",
}

const answered: RequestRow = {
  ...failed,
  ID: "t-ok:0",
  At: "8 Dec 06:39:00",
  AtFull: "2026-12-08 06:39:00 CET",
  Outcome: "ok",
  Status: 200,
  In: "1.0k",
  Out: "200",
  Cached: "400",
  Cost: "$0.2500",
  Unpriced: false,
  Took: "900 ms",
  Cause: "",
  Error: "",
}

function requests(rows: RequestRow[], live = "/api/usage/live"): RequestsData {
  return {
    Base: "/admin/requests",
    Requests: {
      Values: {},
      Everyone: true,
      Facets: {
        people: ["Ada"],
        agentTypes: ["Codex"],
        agents: ["Nova"],
        providers: ["openai"],
        models: ["gpt-5"],
      },
      Filtered: false,
      Clear: "/admin/requests",
      Building: { building: false, done: 0, total: 0 },
      Rows: rows,
      Outcomes: [
        { Label: "All", Href: "/admin/requests", Current: true },
        { Label: "OK", Href: "/admin/requests?outcome=ok", Current: false },
        {
          Label: "Failed",
          Href: "/admin/requests?outcome=failed",
          Current: false,
        },
        {
          Label: "Refused",
          Href: "/admin/requests?outcome=refused",
          Current: false,
        },
      ],
      Newest: "",
      Next: "",
      Export: "/api/usage.csv",
      Live: live,
    },
  }
}

describe("the request log", () => {
  it("lists each call with how it ended, and opens one to say why it failed", async () => {
    vi.stubGlobal("EventSource", Stream)
    renderPage("/admin/requests", "/admin/requests", <RequestsPage />, {
      "/admin/requests": requests([failed, answered]),
    })
    expect(await screen.findAllByTestId("request-row")).toHaveLength(2)
    expect(screen.getByText("no answer")).toBeTruthy()
    expect(screen.getByRole("tab", { name: "Requests" })).toBeTruthy()
    for (const label of ["All", "OK", "Failed", "Refused"]) {
      expect(screen.getByRole("button", { name: label })).toBeTruthy()
    }

    fireEvent.click(
      screen.getByRole("button", {
        name: "Details of the call at 2026-12-08 06:40:01 CET",
      })
    )
    const drawer = await screen.findByRole("dialog")
    expect(drawer.textContent).toContain("never got an answer")
    expect(drawer.textContent).toContain("read: connection reset by peer")
    expect(
      screen
        .getByRole("link", { name: "Draft the policy" })
        .getAttribute("href")
    ).toBe("/admin/usage/room:1")
    expect(
      screen.getByRole("link", { name: "t-cut" }).getAttribute("href")
    ).toBe("/jobs/t-cut")
  })

  it("reads its page again when the server says calls were written", async () => {
    Stream.opened = []
    vi.stubGlobal("EventSource", Stream)
    const { asked } = renderPage(
      "/admin/requests",
      "/admin/requests",
      <RequestsPage />,
      {
        "/admin/requests": requests([answered]),
      }
    )
    await screen.findAllByTestId("request-row")
    const stream = Stream.opened.find((each) => !each.closed)!
    expect(stream.url).toBe("/api/usage/live")
    const read = asked.length
    act(() => stream.write())
    await vi.waitFor(() => expect(asked.length).toBeGreaterThan(read))
  })

  it("leaves a later page as it is while calls come in", async () => {
    Stream.opened = []
    vi.stubGlobal("EventSource", Stream)
    renderPage(
      "/admin/requests?after=abc",
      "/admin/requests",
      <RequestsPage />,
      {
        "/admin/requests?after=abc": requests([answered]),
      }
    )
    await screen.findAllByTestId("request-row")
    expect(Stream.opened.filter((each) => !each.closed)).toHaveLength(0)
  })

  it("opens the call a link names, steps with j and k, and lists the conversation's calls", async () => {
    vi.stubGlobal("EventSource", Stream)
    renderPage(
      "/admin/requests#t-cut%3A3",
      "/admin/requests",
      <RequestsPage />,
      {
        "/admin/requests": requests([answered, failed]),
        "/admin/usage/room:1": {
          Base: "/admin/usage",
          Session: {
            ID: "room:1",
            Person: "Ada",
            Agent: "Nova",
            Engine: "Codex",
            Search: "",
            Calls: [
              {
                At: "8 Dec 05:40:01",
                AtFull: "",
                Task: "t-cut",
                Record: "/jobs/t-cut",
                Model: "gpt-5",
                Provider: "openai",
                Key: "",
                In: "—",
                Out: "—",
                Cache: "—",
                Cost: "no price",
                Refused: "",
                Translated: "",
                Status: 0,
                Unpriced: true,
              },
            ],
            Next: "",
            Newest: "",
          },
        },
      }
    )
    const drawer = await screen.findByRole("dialog")
    expect(drawer.textContent).toContain("never got an answer")
    expect(
      await screen.findByRole("region", { name: "This conversation's calls" })
    ).toBeTruthy()
    expect(
      screen.getByRole("button", { name: "Older call (j)" })
    ).toHaveProperty("disabled", true)
    fireEvent.keyDown(drawer, { key: "k" })
    await vi.waitFor(() =>
      expect(screen.getByRole("dialog").textContent).toContain("OK call")
    )
  })

  it("stops following new calls when Live is switched off", async () => {
    Stream.opened = []
    vi.stubGlobal("EventSource", Stream)
    renderPage("/admin/requests", "/admin/requests", <RequestsPage />, {
      "/admin/requests": requests([answered]),
    })
    await screen.findAllByTestId("request-row")
    expect(Stream.opened.filter((each) => !each.closed)).toHaveLength(1)
    fireEvent.click(screen.getByRole("switch", { name: "Live" }))
    await vi.waitFor(() =>
      expect(Stream.opened.filter((each) => !each.closed)).toHaveLength(0)
    )
  })
})
