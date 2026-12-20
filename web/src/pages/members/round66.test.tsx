import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { describe, expect, it, vi } from "vitest"

import { agentPageOf, membersOf } from "@/pages/members/fixture"
import { membersRoute } from "@/pages/members/members-routes"
import type { AgentData } from "@/pages/members/types"
import { renderRoutes } from "@/test/render"

function draw(page: AgentData, query = "") {
  const at = `/members/agents/a1${query}`
  return renderRoutes(at, membersRoute, {
    "/members": membersOf(),
    [at]: page,
  })
}

describe("review 66: an app choice the server turned away", () => {
  // AppChoice takes only `submit` from useMembersForm, so `failed` is never drawn: the select goes back to its old choice and
  // the person is told nothing, unlike the Skills tab beside it, which shows the reason in an alert.
  it("says why when the server answers with an error", async () => {
    draw(
      agentPageOf(
        (page) =>
          (page.Apps = {
            Apps: [
              {
                ID: "tasks",
                Name: "Tasks",
                Choice: "inherit",
                Default: false,
                SignInAgain: false,
              },
            ],
            Person: true,
            Works: true,
          })
      ),
      "?tab=apps"
    )
    const list = await screen.findByTestId("apps-list")
    const real = globalThis.fetch
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) =>
        init?.method === "POST"
          ? new Response("the agent is not yours", { status: 403 })
          : real(path, init)
      )
    )
    fireEvent.click(
      within(list).getByRole("combobox", {
        name: "What Atlas may do with your Tasks",
      })
    )
    await userEvent.click(await screen.findByRole("option", { name: "Allow" }))
    await waitFor(() =>
      expect(
        (globalThis.fetch as ReturnType<typeof vi.fn>).mock.calls.some(
          ([, init]) => init?.method === "POST"
        )
      ).toBe(true)
    )
    expect(await screen.findByText("the agent is not yours")).toBeTruthy()
  }, 15_000)
})
