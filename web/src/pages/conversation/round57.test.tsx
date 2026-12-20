import { act, renderHook, screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

describe("review 57: use-watch reopen counter", () => {
  // The count of reopens is never reset by a stream that opened and delivered words, so a task followed for hours that drops
  // for six separate reasons (each after a good stretch) loses its stream for good while still live.
  it("keeps following a live task whose stream drops again after each good stretch", async () => {
    vi.useFakeTimers()
    const { useWatch } = await import("@/pages/work/use-watch")
    const sources: {
      onerror: (() => void) | null
      onopen: (() => void) | null
      onmessage: ((e: { data: string }) => void) | null
      readyState: number
    }[] = []
    vi.stubGlobal(
      "EventSource",
      class {
        static CLOSED = 2
        onerror: (() => void) | null = null
        onmessage: ((e: { data: string }) => void) | null = null
        onopen: (() => void) | null = null
        readyState = 0
        constructor() {
          sources.push(this)
        }
        addEventListener() {}
        close() {}
      }
    )
    renderHook(() => useWatch("t1", true, () => {}))
    for (let drop = 0; drop < 7; drop++) {
      const s = sources[sources.length - 1]
      act(() => {
        s.readyState = 1
        s.onopen?.()
        s.onmessage?.({ data: "working" })
      })
      // an hour of good following
      await act(async () => {
        await vi.advanceTimersByTimeAsync(3_600_000)
      })
      act(() => {
        s.readyState = 2
        s.onerror?.()
      })
      await act(async () => {
        await vi.advanceTimersByTimeAsync(2_500)
      })
    }
    expect(sources.length).toBe(8)
  })
})

describe("review 57: counts of one", () => {
  it("says 1 file matches, not 1 files, for a record of one file", async () => {
    const { render } = await import("@testing-library/react")
    const { TaskProof } = await import("@/pages/work/task-proof")
    render(
      <TaskProof
        page={
          {
            Admin: true,
            Job: { ID: "t1" },
            Files: [],
            Proof: {
              Holds: true,
              Signed: true,
              Files: 1,
              Wrong: null,
              Signer: "this server",
              Unchecked: "",
              Key: "k",
              Bundle: "/jobs/t1/bundle",
              Command: "gusto verify",
            },
          } as never
        }
      />
    )
    const { default: userEvent } = await import("@testing-library/user-event")
    await userEvent.click(screen.getByText("Verify this run"))
    expect(document.body.textContent).toMatch(/files? match/)
    expect(document.body.textContent).not.toMatch(/(^|\D)1 files/)
  })

  it("says the sweep frees 1 byte, not 1 bytes", async () => {
    const { render } = await import("@testing-library/react")
    const { KeepingTab } = await import("@/pages/admin/records/keeping-tab")
    render(
      <KeepingTab
        keeping={{
          Used: "1 MB",
          WorkingFolders: "2",
          Jobs: 1,
          Policy: [],
          Removes: false,
          HeldTasks: null,
          HeldPeople: null,
          Upcoming: [
            {
              job: "j1",
              brief: "b",
              kind: "folder",
              state: "finished",
              days: 2,
              bytes: 1,
            },
          ],
          UpcomingFreed: "1 byte",
        }}
      />
    )
    expect(document.body.textContent).not.toMatch(/(^|\D)1 bytes/)
  })
})
