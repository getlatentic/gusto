import { DownloadIcon, EllipsisIcon } from "lucide-react"

import { AppLink } from "@/components/app-link"
import { AgentMark, Loading, Pager } from "@/components/controls"
import { Notice, PageBar, PageBody, PageSub } from "@/components/page"
import { UsageTabs } from "@/components/usage/usage-tabs"
import type { UsagePlace } from "@/components/usage/usage-place"
import { StateToggle, UsageToolbar } from "@/components/usage/usage-toolbar"
import { Button } from "@/components/ui/button"
import { Figure, Figures } from "@/components/figures"
import { Card } from "@/components/ui/card"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyTitle,
} from "@/components/ui/empty"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { budgetLine, type MemberBudget } from "@/domain/usage-budget"
import { usePageData } from "@/lib/api"
import type { UsageData, UsageView } from "@/lib/types"
import { cn } from "@/lib/utils"
import { withBase } from "@/lib/base"
import { plural } from "@/lib/format"

const askedBy = "Asked by"
const agentOwner = "Agent · owner"

// The columns a narrow table leaves out, the least needed first, by the width of the table's own card: the model under 56rem, who
// asked under 48rem, and whose agent under 36rem. The conversation, when, and what it cost always stay.
const narrowHides: Record<string, string> = {
  Model: "@max-4xl:hidden",
  [askedBy]: "@max-3xl:hidden",
  [agentOwner]: "@max-xl:hidden",
}

// Every conversation, what it cost, and whether it worked: a page of the usage index, narrowed and sorted by its address. The
// console's lists everyone's; a person's own lists theirs, under what they have spent of their budget.
export function UsageConversations({ place }: { place: UsagePlace }) {
  const loaded = usePageData<UsageData>()
  const view = loaded.state !== "failed" ? loaded.data?.Usage : undefined
  return (
    <>
      <PageBar title="Usage">
        {view && (
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button variant="outline" size="icon" aria-label="More" />
              }
            >
              <EllipsisIcon />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              <DropdownMenuItem render={<a href={withBase(view.Export)} />}>
                <DownloadIcon /> Download CSV
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </PageBar>
      <PageBody>
        <PageSub>
          Every conversation, what it cost, and whether it worked
        </PageSub>
        <UsageTabs place={place} current="tasks" />
        <Loading loaded={loaded}>
          {(page) => (
            <>
              {page.Mine?.Set && <BudgetLine mine={page.Mine} />}
              {page.Usage ? (
                <Usage view={page.Usage} base={page.Base} />
              ) : (
                <Empty>
                  <EmptyDescription>
                    This server keeps no usage index.
                  </EmptyDescription>
                </Empty>
              )}
            </>
          )}
        </Loading>
      </PageBody>
    </>
  )
}

// BudgetLine is what a person has spent of their own budget this month, or that they have reached it.
function BudgetLine({ mine }: { mine: MemberBudget }) {
  const line = budgetLine(mine)
  return <Notice tone={line.reached ? "bad" : "plain"}>{line.words}</Notice>
}

function Usage({ view, base }: { view: UsageView; base: string }) {
  const { Figures: figures } = view
  const priced = figures.Spent !== "no price" && figures.Spent !== "—"
  return (
    <>
      {view.Building.building && (
        <Notice tone="warn">
          The index is still being built, {view.Building.done} of{" "}
          {view.Building.total} {plural(view.Building.total, "task")}. What is
          below is not yet everything.
        </Notice>
      )}
      {(view.Rows?.length || view.Filtered || view.Values.state?.length) && (
        <UsageToolbar
          // The search box is not drawn anew by its own search, or the person typing in it would lose it.
          key={JSON.stringify({ ...view.Values, q: undefined })}
          view={view}
          base={base}
        />
      )}
      <Figures className="grid-cols-3">
        <Figure
          value={priced ? figures.Spent : "—"}
          label="Spent"
          detail={
            priced ? figures.SpentCaption : "no price is set for these models"
          }
          headline
        />
        <Figure value={String(figures.Calls)} label="Calls" />
        <Figure
          value={String(figures.Refused)}
          label="Refused"
          detail="refused by a cap"
          bad={figures.Refused > 0}
        />
      </Figures>
      <div className="mb-3 flex justify-end">
        <StateToggle states={view.States} />
      </div>

      {view.Rows?.length ? (
        <>
          <Card
            className="@container gap-0 overflow-hidden py-0"
            data-testid="usage-table"
          >
            <Table className="[&_td]:whitespace-nowrap">
              <TableHeader>
                <TableRow>
                  {view.Columns.map((column) => (
                    <TableHead
                      key={column.Label}
                      aria-sort={column.Sorted ? "descending" : undefined}
                      className={cn(
                        column.Num && "text-right",
                        column.Sorted && "text-foreground",
                        narrowHides[column.Label]
                      )}
                    >
                      {column.Href ? (
                        <AppLink
                          href={column.Href}
                          className="text-inherit no-underline hover:text-foreground"
                        >
                          {column.Label}
                        </AppLink>
                      ) : (
                        column.Label
                      )}
                    </TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {view.Rows.map((row) => (
                  <TableRow key={row.ID} data-testid="usage-row">
                    <TableCell title={row.LastFull}>{row.Last}</TableCell>
                    <TableCell className="w-full max-w-0">
                      <span className="flex min-w-0 items-baseline gap-1.5">
                        <AppLink
                          href={row.Href}
                          title={row.ID}
                          className="min-w-0 truncate no-underline underline-offset-4 hover:underline"
                        >
                          {row.Title || row.ID}
                        </AppLink>
                        {row.Turns > 1 && (
                          <span className="shrink-0 text-xs text-muted-foreground">
                            · {row.Turns} turns
                          </span>
                        )}
                      </span>
                    </TableCell>
                    {view.ShowWho && (
                      <TableCell
                        className={cn(
                          "max-w-40 truncate",
                          narrowHides[askedBy]
                        )}
                      >
                        {row.Asked}
                      </TableCell>
                    )}
                    <TableCell
                      className={cn(
                        "max-w-48 truncate",
                        narrowHides[agentOwner]
                      )}
                    >
                      <span
                        className="flex min-w-0 items-center gap-2"
                        title={row.Engine || undefined}
                      >
                        {row.Engine && (
                          <AgentMark
                            mark={row.Mark}
                            markDark={row.MarkDark}
                            name={row.Engine}
                          />
                        )}
                        <span className="truncate">
                          {row.Agent || row.Engine || "—"}{" "}
                          <span className="text-muted-foreground">
                            · {row.Owner}'s
                          </span>
                        </span>
                      </span>
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {row.Cost === "no price" ? (
                        <span className="text-muted-foreground">no price</span>
                      ) : (
                        row.Cost
                      )}
                      {row.Unpriced && (
                        <span className="text-muted-foreground">
                          {" "}
                          {row.Unpriced}
                        </span>
                      )}
                    </TableCell>
                    <TableCell
                      className={cn(
                        "max-w-40 truncate text-muted-foreground",
                        narrowHides.Model
                      )}
                      title={row.Models}
                    >
                      {row.Models}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <Pager newer={view.Newest} older={view.Next} />
          </Card>
          {figures.Unpriced && (
            <p className="mt-3 text-sm text-muted-foreground">
              {figures.Unpriced}
            </p>
          )}
        </>
      ) : (
        <Nothing view={view} />
      )}
    </>
  )
}

function Nothing({ view }: { view: UsageView }) {
  let title = "No model calls yet"
  let words: React.ReactNode =
    "Every call an agent makes goes through the proxy and is listed here, whoever made it."
  if (view.Filtered) {
    title = "No session matches these filters"
    words = (
      <AppLink
        href={view.Clear}
        className="underline decoration-input underline-offset-4 hover:text-foreground"
      >
        Clear them
      </AppLink>
    )
  } else if (view.Values.state?.length) {
    title = "No conversation has failed"
    words = "One is listed here when its latest turn fails."
  } else if (view.Building.building) {
    title = "Nothing is listed yet"
    words = "The index is still being built."
  }
  return (
    <Empty className="border border-dashed">
      <EmptyHeader>
        <EmptyTitle>{title}</EmptyTitle>
        <EmptyDescription>{words}</EmptyDescription>
      </EmptyHeader>
    </Empty>
  )
}
