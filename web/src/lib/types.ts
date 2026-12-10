// The views the server answers at /app/api, as internal/web builds them. Field names are the Go struct fields'.

import type { MemberBudget } from "@/domain/usage-budget"

export interface ConsoleShell {
  sections: { key: string; href: string; label: string }[]
  orgName?: string
  orgPage?: string
}

export interface UsageTabs {
  Summary: string
  Tasks: string
  Current: "summary" | "tasks"
}

// Overview: this month's spend, against the budget.
export interface SpendLine {
  Label: string
  Sub: string
  Href: string
  USD: number
  Calls: number
  Unpriced: boolean
  Budget: number
  Percent: number
  More: number
}

export interface OverviewData {
  MonthName: string
  Budget: {
    Set: boolean
    Limit: number
    Passed: boolean
    Over: number
    Err: string
  }
  BudgetsPage: boolean
  PeopleAll: string
  Percent?: number
  Credit?: { Used: number; Limit: number }
  Spent: {
    USD: number
    Unmeasured: number
    Split: boolean
    Building: boolean
    People: SpendLine[]
    Engines: SpendLine[]
    AllUsage: string
  }
}

// Spending: the month's ledger, day by day.
export interface Tally {
  name?: string
  calls: number
  usd: number
  unmeasured: number
  uncounted: number
  inputTokens: number
  cachedTokens: number
  outputTokens: number
  refused: number
}

export interface SpendingData {
  Base: string
  Tabs: UsageTabs
  Ledger: {
    month: string
    total: Tally
    Months: string[] | null
    Measure: "money" | "tokens"
    Daily:
      { Date: string; Label: string; Height: number; Says: string }[] | null
    DayLabels: string[] | null
    Tops: { Title: string; Name: string; Says: string }[] | null
  }
}

// Usage: the conversations, filtered and sorted.
export interface UsageRow {
  ID: string
  Title: string
  Href: string
  Record: string
  Last: string
  LastFull: string
  Agent: string
  Engine: string
  Harness: string
  Mark: string
  MarkDark: string
  Asked: string
  Owner: string
  Models: string
  Cost: string
  Unpriced: string
  Turns: number
}

// UsageFilters is what the usage's toolbar needs to draw its filters: what is chosen, and what may be chosen.
export interface UsageFilters {
  Values: Record<string, string[]>
  Everyone: boolean
  Facets: {
    people: string[] | null
    agentTypes: string[] | null
    agents: string[] | null
    providers: string[] | null
    models: string[] | null
  }
  Filtered: boolean
  Clear: string
}

export interface UsageView extends UsageFilters {
  Building: { building: boolean; done: number; total: number }
  Figures: {
    Spent: string
    SpentCaption: string
    In: string
    Out: string
    Cache: string
    Unpriced: string
    Calls: number
    Refused: number
  }
  Rows: UsageRow[] | null
  Columns: { Label: string; Href: string; Sorted: string; Num: boolean }[]
  States: { Label: string; Href: string; Count: string; Current: boolean }[]
  ShowWho: boolean
  Newest: string
  Next: string
  Export: string
}

// The request log: each model call on its own line, with what its drawer shows.
export type RequestOutcome = "ok" | "failed" | "refused"

export interface RequestRow {
  ID: string
  At: string
  AtFull: string
  Outcome: RequestOutcome
  Status: number
  Line: number
  Person: string
  Agent: string
  Engine: string
  Mark: string
  MarkDark: string
  Title: string
  Session: string
  SessionHref: string
  Record: string
  Model: string
  Provider: string
  Key: string
  Translated: string
  In: string
  Out: string
  Cached: string
  Cost: string
  Took: string
  Unpriced: boolean
  Cause: string
  Error: string
  Refused: string
}

export interface RequestsView extends UsageFilters {
  Building: { building: boolean; done: number; total: number }
  Rows: RequestRow[] | null
  Outcomes: { Label: string; Href: string; Current: boolean }[]
  Newest: string
  Next: string
  Export: string
  Live: string
}

// RequestCallData is one call for the drawer, found whatever page of the log it is on, with its conversation's calls around it.
export interface RequestCallData {
  Call: RequestRow
  Around: RequestRow[]
}

export interface RequestsData {
  Base: string
  Requests?: RequestsView
}

export interface UsageData {
  Base: string
  Tabs: UsageTabs
  // Mine is a person's own month against their budget, on their own usage only.
  Mine?: MemberBudget
  Usage?: UsageView
}

export interface SessionData {
  Base: string
  Session: {
    ID: string
    Person: string
    Agent: string
    Engine: string
    Search: string
    Calls: {
      At: string
      AtFull: string
      Task: string
      Record: string
      Model: string
      Provider: string
      Key: string
      In: string
      Out: string
      Cache: string
      Cost: string
      Refused: string
      Translated: string
      Status: number
      Unpriced: boolean
    }[]
    Next: string
    Newest: string
  }
}

// People: who is in the organization.
export interface PersonRow {
  Email: string
  Name: string
  Role: string
  LastSignIn: number
  Budget: { Set: boolean; Limit: number; Passed: boolean }
  Spent: { calls: number; usd: number; unmeasured: number } | null
}

export interface PeopleData {
  Refused: string
  Manage?: string
  RoleAction?: string
  Back?: string
  Unreadable?: string
  SpendUnreadable?: string
  Tab?: string
  Tabs?: {
    Key: string
    Label: string
    Href: string
    Count: number
    On: boolean
  }[]
  People?: PersonRow[]
  Pages?: { Shown: string; Previous: string; Next: string }
  Invited?: { Email: string; By: string; Expires: number; Expired: boolean }[]
  Admins?: number
  Tokens?: boolean
  Budgets?: boolean
}
