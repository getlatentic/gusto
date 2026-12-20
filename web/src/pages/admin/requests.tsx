import { useState } from "react"
import { useLocation, useNavigate } from "react-router"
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
import { callInHash, followsLive, steppedFrom } from "@/domain/request-log"
import { dataOf, usePageData, useRefreshPage } from "@/lib/api"
import { withBase } from "@/lib/base"
import type { RequestRow, RequestsData, RequestsView } from "@/lib/types"
import { Switch } from "@/components/ui/switch"
import { Label } from "@/components/ui/label"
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
  const location = useLocation()
  const navigate = useNavigate()
  const [following, setFollowing] = useState(true)
  const refresh = useRefreshPage()
  const firstPage = followsLive(location.search)
  useLiveRefresh(view.Live, following && firstPage, refresh, () =>
    setFollowing(false)
  )
  // The open call is in the address's hash, so a link opens it, and the page's data, which the hash is not part of, is not read again.
  const openID = callInHash(location.hash)
  const rows = view.Rows ?? []
  const onPage = rows.find((row) => row.ID === openID)
  const show = (row?: RequestRow) =>
    navigate(
      { ...location, hash: row ? encodeURIComponent(row.ID) : "" },
      { replace: true }
    )
  return (
    <>
      {view.Building.building && (
        <Notice tone="warn">
          The index is still being built, {view.Building.done} of{" "}
          {view.Building.total} tasks. What is below is not yet everything.
        </Notice>
      )}
      <UsageToolbar key={JSON.stringify(view.Values)} view={view} base={base} />
      <div className="mb-3 flex items-center justify-end gap-4">
        {view.Live && firstPage && (
          <Label className="gap-2 font-normal text-muted-foreground">
            <Switch checked={following} onCheckedChange={setFollowing} />
            Live
          </Label>
        )}
        <StateToggle states={view.Outcomes} label="Which calls" />
      </div>
      {rows.length ? (
        <RequestTable view={view} onOpen={show} />
      ) : (
        <Nothing view={view} base={base} />
      )}
      <RequestDrawer
        id={openID}
        onPage={onPage}
        newer={onPage && steppedFrom(rows, onPage.ID, -1)}
        older={onPage && steppedFrom(rows, onPage.ID, 1)}
        onOpen={show}
        onClose={() => show()}
      />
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
