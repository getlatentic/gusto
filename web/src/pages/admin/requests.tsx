import { useState } from "react"
import { useLocation } from "react-router"
import { DownloadIcon, EllipsisIcon } from "lucide-react"

import { Loading } from "@/components/controls"
import { Notice, PageBar, PageBody, PageSub } from "@/components/page"
import { RequestDrawer } from "@/components/usage/request-drawer"
import { RequestTable } from "@/components/usage/request-table"
import { consoleUsage } from "@/components/usage/usage-place"
import { UsageTabs } from "@/components/usage/usage-tabs"
import { StateToggle, UsageToolbar } from "@/components/usage/usage-toolbar"
import { Button } from "@/components/ui/button"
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
import { AppLink } from "@/components/app-link"
import { followsLive } from "@/domain/request-log"
import { dataOf, usePageData, useRefreshPage } from "@/lib/api"
import { withBase } from "@/lib/base"
import type { RequestsData, RequestsView } from "@/lib/types"
import { useLiveRefresh } from "@/pages/admin/use-live-refresh"

// The console's request log: every model call on its own line, the latest first, new ones arriving while it is open.
export function RequestsPage() {
  const loaded = usePageData<RequestsData>()
  const view = dataOf(loaded)?.Requests
  return (
    <>
      <PageBar title="Usage">
        {view && <ExportMenu href={view.Export} />}
      </PageBar>
      <PageBody>
        <PageSub>Every model call, whether it worked, and why not</PageSub>
        <UsageTabs place={consoleUsage} current="requests" />
        <Loading loaded={loaded}>
          {(page) =>
            page.Requests ? (
              <Requests view={page.Requests} base={page.Base} />
            ) : (
              <Empty>
                <EmptyDescription>
                  This server keeps no usage index.
                </EmptyDescription>
              </Empty>
            )
          }
        </Loading>
      </PageBody>
    </>
  )
}

function ExportMenu({ href }: { href: string }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant="outline" size="icon" aria-label="More" />}
      >
        <EllipsisIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem render={<a href={withBase(href)} />}>
          <DownloadIcon /> Download CSV
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function Requests({ view, base }: { view: RequestsView; base: string }) {
  const [openID, setOpenID] = useState<string>()
  const refresh = useRefreshPage()
  useLiveRefresh(view.Live, followsLive(useLocation().search), refresh)
  const open = view.Rows?.find((row) => row.ID === openID)
  return (
    <>
      {view.Building.building && (
        <Notice tone="warn">
          The index is still being built, {view.Building.done} of{" "}
          {view.Building.total} tasks. What is below is not yet everything.
        </Notice>
      )}
      <UsageToolbar key={JSON.stringify(view.Values)} view={view} base={base} />
      <div className="mb-3 flex justify-end">
        <StateToggle states={view.Outcomes} label="Which calls" />
      </div>
      {view.Rows?.length ? (
        <RequestTable view={view} onOpen={(row) => setOpenID(row.ID)} />
      ) : (
        <Nothing view={view} base={base} />
      )}
      <RequestDrawer row={open} onClose={() => setOpenID(undefined)} />
    </>
  )
}

function Nothing({ view, base }: { view: RequestsView; base: string }) {
  let title = "No model calls yet"
  let words: React.ReactNode =
    "Every call an agent makes goes through the proxy and is listed here as it happens."
  if (view.Filtered || view.Values.outcome?.length) {
    title = "No call matches these filters"
    words = (
      <AppLink
        href={view.Filtered ? view.Clear : base}
        className="underline decoration-input underline-offset-4 hover:text-foreground"
      >
        Clear them
      </AppLink>
    )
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
