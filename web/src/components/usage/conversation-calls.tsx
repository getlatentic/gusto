import { AppLink } from "@/components/app-link"
import { dataOf, useData } from "@/lib/api"
import type { RequestRow, SessionData } from "@/lib/types"
import { cn } from "@/lib/utils"

// shown is how many of the conversation's latest calls the drawer lists before it links to all of them.
const shown = 8

// ConversationCalls are the latest calls of the open call's conversation, those of the same turn marked, so a failure reads in
// the run of calls around it.
export function ConversationCalls({ row }: { row: RequestRow }) {
  const loaded = useData<SessionData>("/app/api" + row.SessionHref)
  const calls = dataOf(loaded)?.Session.Calls ?? []
  if (calls.length === 0) return null
  const turn = row.ID.slice(0, row.ID.lastIndexOf(":"))
  return (
    <section
      aria-label="This conversation's calls"
      className="flex flex-col gap-2"
    >
      <h3 className="m-0 text-sm font-medium">
        This conversation's latest calls
      </h3>
      <ol className="m-0 flex list-none flex-col gap-1 p-0 text-xs">
        {calls.slice(0, shown).map((call, index) => (
          <li
            key={`${call.Task}-${index}`}
            className={cn(
              "grid grid-cols-[auto_auto_1fr_auto] gap-x-3 rounded px-2 py-1 tabular-nums",
              call.Task === turn && "bg-muted"
            )}
          >
            <span>{call.At}</span>
            <span
              className={cn(
                call.Status >= 400 || !call.Status
                  ? "text-destructive"
                  : "text-muted-foreground"
              )}
            >
              {call.Refused ? "refused" : call.Status || "no answer"}
            </span>
            <span className="truncate text-muted-foreground">{call.Model}</span>
            <span>{call.Unpriced ? "—" : call.Cost}</span>
          </li>
        ))}
      </ol>
      <AppLink
        href={row.SessionHref}
        className="text-xs underline decoration-input underline-offset-4 hover:decoration-foreground"
      >
        All of this conversation's calls
      </AppLink>
    </section>
  )
}
