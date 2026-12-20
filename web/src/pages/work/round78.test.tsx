import { fireEvent, screen, waitFor, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { projectOf } from "@/pages/work/fixture"
import { ProjectPage } from "@/pages/work/project-page"
import { renderPage } from "@/test/render"

describe("review 78: the work pages' forms", () => {
  it("sends a routine's Pause once however often it is pressed while the first is on its way", async () => {
    renderPage("/instances/atlas-1", "/instances/:id", <ProjectPage />, {
      "/instances/atlas-1": projectOf({
        Routines: [
          {
            ID: "r1",
            Title: "Morning",
            Prompt: "Summarize",
            Thread: "t1",
            When: "daily at 08:00",
            Paused: false,
            Last: null,
          },
        ] as never,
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
    const list = await screen.findByTestId("routines")
    const pause = within(list).getByRole("button", { name: "Pause" })
    fireEvent.submit(pause.closest("form")!)
    await waitFor(() => expect(posts).toHaveLength(1))
    fireEvent.click(pause)
    fireEvent.submit(pause.closest("form")!)
    expect(posts).toHaveLength(1)
    answer(new Response("", { status: 200 }))
  })
})
