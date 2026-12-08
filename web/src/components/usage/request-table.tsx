import { AgentMark, Pager } from "@/components/controls"
import { Badge } from "@/components/ui/badge"
import { Card } from "@/components/ui/card"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { outcomeOf, statusOf } from "@/domain/request-log"
import type { RequestRow, RequestsView } from "@/lib/types"
import { cn } from "@/lib/utils"

// The columns a narrow table leaves out, the least needed first, by the width of the table's own card. The time, the outcome,
// the conversation and the cost always stay.
const hides = {
  took: "@max-5xl:hidden",
  tokens: "@max-4xl:hidden",
  model: "@max-3xl:hidden",
  agent: "@max-2xl:hidden",
  person: "@max-xl:hidden",
}

// RequestTable is one page of the log, a call a line, the latest first. Choosing a line opens its details.
export function RequestTable({
  view,
  onOpen,
}: {
  view: RequestsView
  onOpen: (row: RequestRow) => void
}) {
  return (
    <Card
      className="@container gap-0 overflow-hidden py-0"
      data-testid="request-table"
    >
      <Table className="[&_td]:whitespace-nowrap">
        <TableHeader>
          <TableRow>
            <TableHead>Time (UTC)</TableHead>
            <TableHead>Status</TableHead>
            <TableHead className={hides.person}>Person</TableHead>
            <TableHead className={hides.agent}>Agent</TableHead>
            <TableHead>Conversation</TableHead>
            <TableHead className={hides.model}>Model</TableHead>
            <TableHead className={cn("text-right", hides.tokens)}>
              Tokens in / out
            </TableHead>
            <TableHead className="text-right">Cost</TableHead>
            <TableHead className={cn("text-right", hides.took)}>Took</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {view.Rows?.map((row) => (
            <RequestLine key={row.ID} row={row} onOpen={onOpen} />
          ))}
        </TableBody>
      </Table>
      <Pager newer={view.Newest} older={view.Next} />
    </Card>
  )
}

function RequestLine({
  row,
  onOpen,
}: {
  row: RequestRow
  onOpen: (row: RequestRow) => void
}) {
  return (
    <TableRow
      data-testid="request-row"
      className="cursor-pointer"
      onClick={() => onOpen(row)}
    >
      <TableCell title={row.AtFull}>
        <button
          type="button"
          className="text-left tabular-nums hover:underline"
          aria-label={`Details of the call at ${row.AtFull}`}
          onClick={(event) => {
            event.stopPropagation()
            onOpen(row)
          }}
        >
          {row.At}
        </button>
      </TableCell>
      <TableCell>
        <OutcomeBadge row={row} />
      </TableCell>
      <TableCell className={cn("max-w-40 truncate", hides.person)}>
        {row.Person}
      </TableCell>
      <TableCell className={cn("max-w-44 truncate", hides.agent)}>
        <span className="flex min-w-0 items-center gap-2" title={row.Engine}>
          {row.Engine && (
            <AgentMark
              mark={row.Mark}
              markDark={row.MarkDark}
              name={row.Engine}
            />
          )}
          <span className="truncate">{row.Agent || row.Engine || "—"}</span>
        </span>
      </TableCell>
      <TableCell
        className="w-full max-w-0 truncate"
        title={row.Title || row.Session}
      >
        {row.Title || row.Session}
      </TableCell>
      <TableCell
        className={cn("max-w-44 truncate text-muted-foreground", hides.model)}
        title={row.Model}
      >
        {row.Model}
      </TableCell>
      <TableCell className={cn("text-right tabular-nums", hides.tokens)}>
        {row.In} / {row.Out}
      </TableCell>
      <TableCell className="text-right tabular-nums">
        {row.Unpriced ? (
          <span className="text-muted-foreground">no price</span>
        ) : (
          row.Cost
        )}
      </TableCell>
      <TableCell className={cn("text-right tabular-nums", hides.took)}>
        {row.Took}
      </TableCell>
    </TableRow>
  )
}

// OutcomeBadge is how a call ended and, for one that failed, the provider's status.
export function OutcomeBadge({ row }: { row: RequestRow }) {
  if (row.Outcome === "ok")
    return (
      <span className="text-muted-foreground tabular-nums">{row.Status}</span>
    )
  return (
    <Badge variant={row.Outcome === "failed" ? "destructive" : "outline"}>
      {row.Outcome === "failed" ? statusOf(row) : outcomeOf(row)}
    </Badge>
  )
}
