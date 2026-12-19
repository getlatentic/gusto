import { fireEvent, screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { UsagePage } from "@/pages/admin/usage"
import { renderPage } from "@/test/render"
import type { UsageData } from "@/lib/types"

const view = (): UsageData => ({
  Base: "/admin/usage",
  Tabs: { Summary: "/admin/spending", Tasks: "/admin/usage", Current: "tasks" },
  Usage: {
    // The server's Values hold the filter only: sort and limit are not in them.
    Values: {},
    Everyone: true,
    Facets: {
      people: ["ada@acme.com"],
      agentTypes: [],
      agents: [],
      providers: [],
      models: [],
    },
    Building: { building: false, done: 0, total: 0 },
    Figures: {
      Spent: "$1.25",
      SpentCaption: "spent, all time",
      In: "1",
      Out: "1",
      Cache: "0%",
      Unpriced: "",
      Calls: 4,
      Refused: 0,
    },
    Rows: [],
    Columns: [
      {
        Label: "Cost",
        Href: "/admin/usage?sort=cost",
        Sorted: "descending",
        Num: true,
      },
    ],
    States: [
      {
        Label: "All",
        Href: "/admin/usage?sort=cost",
        Count: "",
        Current: true,
      },
    ],
    ShowWho: true,
    Filtered: true,
    Clear: "/admin/usage",
    Newest: "",
    Next: "",
    Export: "/api/usage.csv",
  },
})

describe("review 79", () => {
  it("keeps the sort a person chose when they narrow the table", async () => {
    const at = "/admin/usage?sort=cost&limit=100"
    const drawn = renderPage(at, "/admin/usage", <UsagePage />, {
      [at]: view(),
    })
    fireEvent.click(await screen.findByRole("button", { name: "Any date" }))
    fireEvent.click(await screen.findByRole("button", { name: "Today" }))
    await waitFor(() => expect(drawn.asked.length).toBeGreaterThan(1))
    const next = drawn.asked[drawn.asked.length - 1]
    expect(next).toContain("from=")
    expect(next).toContain("sort=cost")
    expect(next).toContain("limit=100")
  })
})
