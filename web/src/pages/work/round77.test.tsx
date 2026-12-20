import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { projectOf } from "@/pages/work/fixture"
import { ProjectPage } from "@/pages/work/project-page"
import { renderPage } from "@/test/render"

describe("review 77: the work pages' forms", () => {
  it("sends a shared app's Stop once however often it is pressed while the first is on its way", async () => {
    renderPage("/instances/atlas-1", "/instances/:id", <ProjectPage />, {
      "/instances/atlas-1": projectOf({
        Sharing: true,
        Runs: true,
        Apps: [
          {
            ID: "a1",
            State: "live",
            Link: "/apps/a1/",
            Folder: "",
            Command: "node server.js",
            Note: "",
            Port: 8080,
          },
        ],
      }),
    })
    const reads = globalThis.fetch as unknown as (
      ...args: unknown[]
    ) => Promise<Response>
    const posts: string[] = []
    let answer: (response: Response) => void = () => {}
    vi.stubGlobal(
      "fetch",
      vi.fn(async (path: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          posts.push(path)
          return new Promise<Response>((resolve) => (answer = resolve))
        }
        return reads(path, init)
      })
    )
    const apps = await screen.findByTestId("apps")
    const stop = within(apps).getByRole("button", { name: "Stop" })
    fireEvent.submit(stop.closest("form")!)
    await waitFor(() => expect(posts).toHaveLength(1))
    fireEvent.click(stop)
    fireEvent.submit(stop.closest("form")!)
    expect(posts).toHaveLength(1)
    answer(new Response("", { status: 200 }))
  })
})
