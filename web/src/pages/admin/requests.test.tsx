import { fireEvent, screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { RequestsPage } from "@/pages/admin/requests"
import {
  answered,
  failed,
  requests,
  Stream,
} from "@/pages/admin/requests-fixtures"
import { renderPage } from "@/test/render"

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
})
