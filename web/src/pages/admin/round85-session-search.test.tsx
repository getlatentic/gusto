import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it } from "vitest"

import { UsageSessionPage } from "@/pages/admin/usage-session"
import { renderPage } from "@/test/render"
import type { SessionData } from "@/lib/types"

function session(search: string): SessionData {
  return {
    Base: "/admin/usage",
    Session: {
      ID: "room:1",
      Person: "ada@acme.com",
      Agent: "Nova",
      Engine: "Codex",
      Search: search,
      Calls: [],
      Next: "",
      Newest: "",
    },
  }
}

describe("review 85: a session's search box", () => {
  it("keeps the focus and the words typed while its own search is read", async () => {
    renderPage(
      "/admin/usage/room:1",
      "/admin/usage/:session",
      <UsageSessionPage />,
      {
        "/admin/usage/room:1": session(""),
        "/admin/usage/room%3A1?q=ab": session("ab"),
      }
    )
    const user = userEvent.setup()
    const box = (await screen.findByRole("searchbox")) as HTMLInputElement
    await user.type(box, "ab")
    await waitFor(
      () => expect(screen.getByRole("link", { name: /Reset/ })).toBeTruthy(),
      { timeout: 3000 }
    )
    const after = screen.getByRole("searchbox") as HTMLInputElement
    expect(after.value).toBe("ab")
    expect(document.activeElement).toBe(after)
  })
})
