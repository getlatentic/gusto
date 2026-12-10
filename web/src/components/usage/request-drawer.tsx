import { ChevronDownIcon, ChevronUpIcon } from "lucide-react"

import { AppLink } from "@/components/app-link"
import { ConversationCalls } from "@/components/usage/conversation-calls"
import { Button } from "@/components/ui/button"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import {
  callPath,
  outcomeOf,
  statusOf,
  stepOf,
  tokensOf,
} from "@/domain/request-log"
import { dataOf, useData } from "@/lib/api"
import { withBase } from "@/lib/base"
import type { RequestCallData, RequestRow } from "@/lib/types"

const linkLook =
  "underline decoration-input underline-offset-4 hover:decoration-foreground"

// RequestDrawer is the call id names in full: why it failed in words first, then what it cost, when, and where it came from,
// then the calls around it in its conversation. The call is read on its own, so a link to a call on another page opens it and a
// refresh that moves it off this page leaves it open; the page's row shows meanwhile. j and k, or the arrows, step to the older
// and newer call on the page.
export function RequestDrawer({
  id,
  onPage,
  newer,
  older,
  onOpen,
  onClose,
}: {
  id: string
  onPage: RequestRow | undefined
  newer: RequestRow | undefined
  older: RequestRow | undefined
  onOpen: (row: RequestRow) => void
  onClose: () => void
}) {
  const loaded = useData<RequestCallData>(callPath(id), { skip: !id })
  const read = dataOf(loaded)
  const found = read?.Call.ID === id ? read : undefined
  const row = found?.Call ?? onPage
  const step = (key: string) => {
    const by = stepOf(key)
    const next = by === 1 ? older : by === -1 ? newer : undefined
    if (next) onOpen(next)
    return next !== undefined
  }
  return (
    <Sheet open={id !== ""} onOpenChange={(open) => !open && onClose()}>
      <SheetContent
        className="w-full overflow-y-auto sm:max-w-md"
        onKeyDown={(event) => {
          if (step(event.key)) event.preventDefault()
        }}
      >
        {row && (
          <>
            <SheetHeader className="pr-12">
              <div className="flex items-center gap-2">
                <SheetTitle className="flex-1">
                  {outcomeOf(row)} call
                </SheetTitle>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Newer call (k)"
                  disabled={!newer}
                  focusableWhenDisabled
                  onClick={() => newer && onOpen(newer)}
                >
                  <ChevronUpIcon />
                </Button>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Older call (j)"
                  disabled={!older}
                  focusableWhenDisabled
                  onClick={() => older && onOpen(older)}
                >
                  <ChevronDownIcon />
                </Button>
              </div>
              <SheetDescription>
                {row.Model} at {row.AtFull}
              </SheetDescription>
            </SheetHeader>
            <Details row={row} around={found?.Around} />
          </>
        )}
        {!row && loaded.state === "failed" && (
          <SheetHeader>
            <SheetTitle>No such call</SheetTitle>
            <SheetDescription>
              The index holds no call {id}. The link may be cut short.
            </SheetDescription>
          </SheetHeader>
        )}
      </SheetContent>
    </Sheet>
  )
}

function Details({
  row,
  around,
}: {
  row: RequestRow
  around: RequestRow[] | undefined
}) {
  return (
    <div className="flex flex-col gap-5 px-4 pb-6">
      {row.Cause && (
        <section aria-label="Why" className="flex flex-col gap-2">
          <p className="m-0">{row.Cause}</p>
          {row.Error && (
            <pre className="m-0 rounded-md bg-muted p-3 text-xs break-words whitespace-pre-wrap">
              {row.Error}
            </pre>
          )}
        </section>
      )}
      <dl className="m-0 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        <Fact term="Status">{statusOf(row)}</Fact>
        <Fact term="Tokens">{tokensOf(row)}</Fact>
        <Fact term="Cost">{row.Unpriced ? "no price" : row.Cost}</Fact>
        <Fact term="Took">{row.Took}</Fact>
        {row.Provider && (
          <Fact term="Provider">
            {row.Provider}
            {row.Key && (
              <span className="text-muted-foreground"> · key {row.Key}</span>
            )}
          </Fact>
        )}
        {row.Translated && (
          <Fact term="Translated">from the {row.Translated} API</Fact>
        )}
        <Fact term="Person">{row.Person}</Fact>
        <Fact term="Agent">{row.Agent || row.Engine || "—"}</Fact>
        <Fact term="Conversation">
          <AppLink href={row.SessionHref} className={linkLook}>
            {row.Title || row.Session}
          </AppLink>
        </Fact>
        <Fact term="Turn">
          <a href={withBase(row.Record)} className={linkLook}>
            {row.ID.slice(0, row.ID.lastIndexOf(":"))}
          </a>
        </Fact>
      </dl>
      {around && <ConversationCalls open={row} around={around} />}
    </div>
  )
}

function Fact({ term, children }: { term: string; children: React.ReactNode }) {
  return (
    <>
      <dt className="text-muted-foreground">{term}</dt>
      <dd className="m-0 min-w-0 break-words">{children}</dd>
    </>
  )
}
