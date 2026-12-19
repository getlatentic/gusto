import type { RequestRow, RequestsData } from "@/lib/types"

// Stream is the server's word that calls were written, as the page's EventSource.
export class Stream {
  static CLOSED = 2
  static opened: Stream[] = []
  url: string
  closed = false
  readyState = 1
  private heard = new Map<string, (() => void)[]>()
  constructor(url: string) {
    this.url = url
    Stream.opened.push(this)
  }
  addEventListener(name: string, listener: () => void) {
    this.heard.set(name, [...(this.heard.get(name) ?? []), listener])
  }
  close() {
    this.closed = true
  }
  say(name: "ready" | "written" | "error") {
    for (const listener of this.heard.get(name) ?? []) listener()
  }
  write() {
    this.say("written")
  }
  // refuse is the server turning the stream away, as when too many pages follow it.
  refuse() {
    this.readyState = Stream.CLOSED
    this.say("error")
  }
}

// following are the streams the page holds open.
export function following(): Stream[] {
  return Stream.opened.filter((each) => !each.closed)
}

export const failed: RequestRow = {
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

export const answered: RequestRow = {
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

export function requests(
  rows: RequestRow[],
  live = "/api/usage/live"
): RequestsData {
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
