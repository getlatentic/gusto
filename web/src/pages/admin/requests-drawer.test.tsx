import { act, fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { RequestsPage } from "@/pages/admin/requests"
import {
  answered,
  failed,
  following,
  requests,
  Stream,
} from "@/pages/admin/requests-fixtures"
import type { RequestCallData, RequestRow } from "@/lib/types"
import { renderPage } from "@/test/render"

function openLog(at: string, data: Record<string, unknown>) {
  Stream.opened = []
  vi.stubGlobal("EventSource", Stream)
  return renderPage(at, "/admin/requests", <RequestsPage />, data)
}

// callData is the drawer's read of one call, keyed as the test server finds it.
function callData(call: RequestRow, around: RequestRow[]) {
  const data: RequestCallData = { Call: call, Around: around }
  return { ["/admin/requests/" + encodeURIComponent(call.ID)]: data }
}

function many(n: number): RequestRow[] {
  return Array.from({ length: n }, (_, i) => ({
    ...answered,
    ID: `new${i}:0`,
    AtFull: `new ${i}`,
  }))
}

const before: RequestRow = {
  ...answered,
  ID: "t-before:0",
  At: "8 Dec 06:30:00",
}
const after: RequestRow = { ...answered, ID: "t-after:0", At: "8 Dec 06:50:00" }

describe("the request log's drawer", () => {
  it("opens the call a link names, steps with j and k, and marks it among its conversation's calls", async () => {
    openLog("/admin/requests#t-cut%3A3", {
      "/admin/requests": requests([answered, failed]),
      ...callData(failed, [after, failed, before]),
    })
    const drawer = await screen.findByRole("dialog")
    expect(drawer.textContent).toContain("never got an answer")
    const around = await screen.findByRole("region", {
      name: "This conversation's calls",
    })
    const marked = around.querySelectorAll("li[aria-current]")
    expect(around.querySelectorAll("li")).toHaveLength(3)
    expect(marked).toHaveLength(1)
    expect(marked[0].textContent).toContain("no answer")
    expect(
      screen
        .getByRole("button", { name: "Older call (j)" })
        .getAttribute("aria-disabled")
    ).toBe("true")
    fireEvent.keyDown(drawer, { key: "k" })
    await vi.waitFor(() =>
      expect(screen.getByRole("dialog").textContent).toContain("OK call")
    )
  })

  it("opens a call that is not on this page", async () => {
    openLog("/admin/requests#t-cut%3A3", {
      "/admin/requests": requests([answered]),
      ...callData(failed, [failed]),
    })
    const drawer = await screen.findByRole("dialog")
    await vi.waitFor(() =>
      expect(drawer.textContent).toContain("never got an answer")
    )
  })

  it("stays open when a live refresh moves its call off the page", async () => {
    const data: Record<string, unknown> = {
      "/admin/requests": requests([failed, answered]),
      ...callData(failed, [failed]),
    }
    openLog("/admin/requests#t-cut%3A3", data)
    await screen.findByRole("region", { name: "This conversation's calls" })
    data["/admin/requests"] = requests(many(50))
    act(() => following()[0].write())
    await vi.waitFor(() =>
      expect(screen.getAllByTestId("request-row")).toHaveLength(50)
    )
    expect(screen.getByRole("dialog").textContent).toContain(
      "never got an answer"
    )
  })

  it("says so when a link names no call", async () => {
    openLog("/admin/requests#gone%3A1", {
      "/admin/requests": requests([answered]),
    })
    expect(await screen.findByText("No such call")).toBeTruthy()
  })

  it("shows the log when a link is mangled", async () => {
    openLog("/admin/requests#%E0%A4%A", {
      "/admin/requests": requests([failed, answered]),
    })
    expect(await screen.findAllByTestId("request-row")).toHaveLength(2)
  })

  it("leaves the arrow keys to scroll when there is no call to step to", async () => {
    openLog("/admin/requests#t-cut%3A3", {
      "/admin/requests": requests([failed]),
    })
    const drawer = await screen.findByRole("dialog")
    expect(fireEvent.keyDown(drawer, { key: "ArrowDown" })).toBe(true)
    expect(fireEvent.keyDown(drawer, { key: "ArrowUp" })).toBe(true)
  })
})
