import { render } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { Summary } from "@/pages/conversation/changes-summary"
import type { ChangesData } from "@/pages/conversation/types"

const page = (change: Partial<ChangesData>): ChangesData => ({
  Turn: "t1",
  Said: "write it",
  Conversation: "/instances/p1/threads/1",
  Room: false,
  Agent: "Ada",
  Unasked: "",
  Done: true,
  Split: false,
  Own: false,
  LeftOut: [],
  LeftOutCount: 0,
  AlsoBrought: [],
  AlsoBroughtCount: 0,
  Unstaged: [],
  UnstagedCount: 0,
  UnstagedAll: false,
  Files: 0,
  Patch: null,
  ...change,
})

describe("the paths not recorded", () => {
  // A path the record lists twice is drawn as listed, each a child of its own.
  it("names a path the record lists twice without a duplicate React key", () => {
    const errors = vi.spyOn(console, "error").mockImplementation(() => {})
    render(
      <Summary
        page={page({
          Unstaged: ["build/out.sock", "build/out.sock"],
          UnstagedCount: 2,
        })}
        listed={0}
        onWhole={() => {}}
        focusToggle={false}
      />
    )
    const warnings = errors.mock.calls.filter((call) =>
      String(call[0]).includes("same key")
    )
    errors.mockRestore()
    expect(warnings).toHaveLength(0)
  })
})
