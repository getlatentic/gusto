import { describe, expect, it } from "vitest"

import { appPageMatcher } from "@/router/app-pages"
import { appRoutes } from "@/router/app-routes"
import { makeStore } from "@/store"

const isAppPage = appPageMatcher(appRoutes(makeStore()))

describe("the app's pages", () => {
  it("are every page the route table draws, whatever the query or fragment", () => {
    for (const page of [
      "/chat",
      "/rooms/new",
      "/instances/atlas-1/threads/1",
      "/members",
      "/members/agents/scout",
      "/members/people/ada",
      "/admin",
      "/admin/spending",
      "/admin/usage",
      "/admin/usage/s1",
      "/admin/people",
      "/admin/budgets",
      "/admin/tokens",
      "/admin/records",
      "/admin/models",
      "/admin/apps",
      "/admin/skill-sets/writing",
      "/admin/integrations/github",
      "/files",
      "/instances/atlas-1/file",
      "/jobs/t1/files/transcript.log",
      "/setups",
      "/setups/review",
      "/presets",
      "/templates/review",
      "/new/blank",
      "/instances/new",
      "/usage",
      "/usage/s1",
      "/spend",
      "/connections",
      "/device",
      "/jobs",
      "/jobs?state=failed",
      "/jobs/t1",
      "/instances/atlas-1#routines",
      "/engines",
      "/compare",
      "/compare/l1",
      "/login?desktop=1",
    ])
      expect(isAppPage(page), page).toBe(true)
  })

  it("leave out the pages the server draws, and addresses that are not the server's paths", () => {
    for (const page of [
      "/instances/atlas-1/files",
      "/instances/atlas-1/files?from=%2Finstances%2Fatlas-1%2Fthreads%2F1",
      "/jobs/t1/bundle",
      "/admin/people/ada",
      "/app/folder",
      "/logout",
      "https://example.com/chat",
      "//example.com/chat",
      "//chat",
      "chat",
      "",
    ])
      expect(isAppPage(page), page).toBe(false)
  })
})
