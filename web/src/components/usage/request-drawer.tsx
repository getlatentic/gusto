import { AppLink } from "@/components/app-link"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import { outcomeOf, statusOf, tokensOf } from "@/domain/request-log"
import { withBase } from "@/lib/base"
import type { RequestRow } from "@/lib/types"

const linkLook =
  "underline decoration-input underline-offset-4 hover:decoration-foreground"

// RequestDrawer is one call in full: why it failed in words first, then what it cost, when, and where it came from.
export function RequestDrawer({
  row,
  onClose,
}: {
  row: RequestRow | undefined
  onClose: () => void
}) {
  return (
    <Sheet open={row !== undefined} onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="w-full overflow-y-auto sm:max-w-md">
        {row && <Details row={row} />}
      </SheetContent>
    </Sheet>
  )
}

function Details({ row }: { row: RequestRow }) {
  return (
    <>
      <SheetHeader>
        <SheetTitle>{outcomeOf(row)} call</SheetTitle>
        <SheetDescription>
          {row.Model} at {row.AtFull}
        </SheetDescription>
      </SheetHeader>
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
      </div>
    </>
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
