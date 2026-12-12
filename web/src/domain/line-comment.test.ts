import { describe, expect, it } from "vitest"

import { lineComment } from "@/domain/line-comment"

describe("lineComment", () => {
  it("quotes the file and the line a comment is about", () => {
    expect(
      lineComment(
        "src/app.ts",
        { Kind: "added", Old: 0, New: 12, Text: "const x = 1" },
        "  why 1?  ",
        "Ada",
        false
      )
    ).toBe("About src/app.ts, line 12:\n> const x = 1\n\nwhy 1?")
  })

  it("names a removed line by its number before the turn", () => {
    expect(
      lineComment(
        "a.go",
        { Kind: "removed", Old: 7, New: 0, Text: "return nil" },
        "keep this",
        "Ada",
        false
      )
    ).toBe("About a.go, the line 7 it removed:\n> return nil\n\nkeep this")
  })

  it("asks the agent by name in a room, and quotes nothing for a blank line", () => {
    expect(
      lineComment(
        "a.go",
        { Kind: "context", Old: 3, New: 4, Text: "" },
        "a gap here?",
        "Ada",
        true
      )
    ).toBe("@Ada About a.go, line 4:\n\na gap here?")
  })
})

describe("lineComment's quote", () => {
  const line = (Text: string) => ({
    Kind: "added" as const,
    Old: 0,
    New: 1,
    Text,
  })

  it("asks nobody the quoted line names", () => {
    const said = lineComment(
      "a.go",
      line("TODO @Bob deploy"),
      "no",
      "Ada",
      true
    )
    expect(said.startsWith("@Ada About a.go")).toBe(true)
    expect(said).not.toContain("@Bob")
    expect(said).toContain("@‍Bob")
  })

  it("quotes only the start of a long line", () => {
    const said = lineComment(
      "min.js",
      line("x".repeat(200_000)),
      "why",
      "Ada",
      false
    )
    expect(said.length).toBeLessThan(300)
    expect(said).toContain("…")
  })
})
