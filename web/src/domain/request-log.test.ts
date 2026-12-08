import { describe, expect, it } from "vitest"

import {
  followsLive,
  outcomeOf,
  statusOf,
  tokensOf,
} from "@/domain/request-log"
import type { RequestRow } from "@/lib/types"

function row(change: Partial<RequestRow>): RequestRow {
  return {
    ID: "t:0",
    At: "",
    AtFull: "",
    Outcome: "ok",
    Status: 200,
    Line: 0,
    Person: "",
    Agent: "",
    Engine: "",
    Mark: "",
    MarkDark: "",
    Title: "",
    Session: "",
    SessionHref: "",
    Record: "",
    Model: "",
    Provider: "",
    Key: "",
    Translated: "",
    In: "1.0k",
    Out: "200",
    Cached: "400",
    Cost: "",
    Took: "",
    Unpriced: false,
    Cause: "",
    Error: "",
    Refused: "",
    ...change,
  }
}

describe("the request log's words", () => {
  it("names each outcome and a missing status", () => {
    expect(outcomeOf(row({ Outcome: "refused" }))).toBe("Refused")
    expect(statusOf(row({ Status: 0 }))).toBe("no answer")
    expect(statusOf(row({ Status: 429 }))).toBe("429")
  })

  it("says the cached tokens only when there are some", () => {
    expect(tokensOf(row({}))).toBe("1.0k in (400 cached), 200 out")
    expect(tokensOf(row({ Cached: "—" }))).toBe("1.0k in, 200 out")
    expect(tokensOf(row({ Cached: "0" }))).toBe("1.0k in, 200 out")
  })

  it("follows new calls only on the first page", () => {
    expect(followsLive("")).toBe(true)
    expect(followsLive("?outcome=failed")).toBe(true)
    expect(followsLive("?outcome=failed&after=abc")).toBe(false)
  })
})
