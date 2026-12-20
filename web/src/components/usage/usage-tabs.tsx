import { LinkTabs } from "@/components/controls"
import type { UsagePlace } from "@/components/usage/usage-place"

// The views of the usage: the month's summary, the conversations one by one, and, in the console, every call on its own line.
export function UsageTabs({
  place,
  current,
}: {
  place: UsagePlace
  current: "summary" | "tasks" | "requests"
}) {
  const tabs = [
    { key: "summary", label: "Summary", href: place.summary },
    { key: "tasks", label: "Conversations", href: place.conversations },
  ]
  if (place.requests)
    tabs.push({ key: "requests", label: "Requests", href: place.requests })
  return <LinkTabs label="Usage views" current={current} tabs={tabs} />
}
