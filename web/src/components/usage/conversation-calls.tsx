import { AppLink } from "@/components/app-link"
import { statusOf } from "@/domain/request-log"
import type { RequestRow } from "@/lib/types"
import { cn } from "@/lib/utils"

// ConversationCalls are the calls on each side of the open one in its conversation, the latest first, the open one marked, so a
// failure reads in the run of calls around it.
export function ConversationCalls({
  open,
  around,
}: {
  open: RequestRow
  around: RequestRow[]
}) {
  return (
    <section
      aria-label="This conversation's calls"
      className="flex flex-col gap-2"
    >
      <h3 className="m-0 text-sm font-medium">
        Around it in this conversation
      </h3>
      <ol className="m-0 flex list-none flex-col gap-1 p-0 text-xs">
        {around.map((call) => (
          <li
            key={call.ID}
            aria-current={call.ID === open.ID || undefined}
            className={cn(
              "grid grid-cols-[auto_auto_1fr_auto] gap-x-3 rounded px-2 py-1 tabular-nums",
              call.ID === open.ID && "bg-muted"
            )}
          >
            <span>{call.At}</span>
            <span
              className={cn(
                call.Outcome === "ok"
                  ? "text-muted-foreground"
                  : "text-destructive"
              )}
            >
              {call.Refused ? "refused" : statusOf(call)}
            </span>
            <span className="truncate text-muted-foreground">{call.Model}</span>
            <span>{call.Unpriced ? "—" : call.Cost}</span>
          </li>
        ))}
      </ol>
      <AppLink
        href={open.SessionHref}
        className="text-xs underline decoration-input underline-offset-4 hover:decoration-foreground"
      >
        All of this conversation's calls
      </AppLink>
    </section>
  )
}
