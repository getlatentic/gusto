import { useEffect, useRef, useState } from "react"
import { useLocation, useNavigate } from "react-router"

import { AgentMark } from "@/components/controls"
import { Notice, PageBar } from "@/components/page"
import { pagePath, usePageData } from "@/lib/api"
import { api } from "@/store/api"
import { useShell } from "@/lib/shell"
import { QueuedMessages } from "@/pages/conversation/queued-messages"
import { AddDialog } from "@/pages/conversation/add-dialog"
import { CommentNote } from "@/pages/conversation/comment-note"
import {
  ConversationComposer,
  type ComposerHandle,
} from "@/pages/conversation/conversation-composer"
import {
  ConversationContext,
  type Conversation,
} from "@/pages/conversation/conversation-context"
import { ConversationActions } from "@/pages/conversation/conversation-header"
import {
  FilePanel,
  roomFilesTab,
  type OpenFile,
} from "@/pages/conversation/file-panel"
import { GuidelinesDialog } from "@/pages/conversation/guidelines-dialog"
import { MembersDialog } from "@/pages/conversation/members-dialog"
import { useRoomDialog } from "@/pages/conversation/room-dialog"
import { TurnList } from "@/pages/conversation/turn-list"
import type { ConversationData } from "@/pages/conversation/types"
import { useRoomForm } from "@/pages/conversation/use-room-form"
import { useChatDetail } from "@/pages/conversation/use-chat-detail"
import { useReplyEnded } from "@/pages/conversation/use-live-reply"
import { useRoomLive } from "@/pages/conversation/use-room-live"
import { withBase } from "@/lib/base"

// ConversationPage is one conversation: with one agent, or a room of people and agents.
export function ConversationPage() {
  const where = useLocation()
  // A preview that is starting is looked at again every few seconds until it has.
  const cached = api.endpoints.page.useQueryState(pagePath(where))
    .currentData as ConversationData | undefined
  const loaded = usePageData<ConversationData>({
    pollingInterval: cached?.Starting ? 3_000 : 0,
  })
  // What is on screen is the page of this address: read, or still held while it is read again or the read failed. A page of another
  // address is not shown under this one. Only a page never read, or gone, is the error.
  const page = loaded.state === "ready" ? loaded.data : cached
  if (
    loaded.state === "failed" &&
    ([401, 403, 404].includes(loaded.status) || !page)
  ) {
    return (
      <>
        <PageBar title="Conversation" />
        <Notice>
          {loaded.status === 404
            ? "There is nothing here."
            : `This could not be read: ${loaded.message}`}
        </Notice>
      </>
    )
  }
  if (!page) return <PageBar title="Conversation" />
  const stale =
    loaded.state === "failed"
      ? loaded.message
      : loaded.state === "ready"
        ? loaded.stale
        : undefined
  return (
    <>
      {stale && (
        <Notice>
          The latest changes did not load ({stale}). What is shown may be out of
          date.
        </Notice>
      )}
      <Conversation key={page.Path} page={page} />
    </>
  )
}

// wide is whether files open beside the conversation rather than in a page of their own.
const wide = () => window.matchMedia("(min-width: 72rem)").matches

function Conversation({ page }: { page: ConversationData }) {
  const admin = useShell().data?.Admin ?? false
  const live = useRoomLive(page)
  useReplyEnded(page, live.turns.Turns ?? [])
  const forms = useRoomForm(page)
  const [dialog, showDialog] = useRoomDialog()
  const composer = useRef<ComposerHandle>(null)
  const [files, setFiles] = useState<OpenFile[]>([])
  const [current, setCurrent] = useState("")
  const navigate = useNavigate()
  const { search } = useLocation()
  // here says the conversation is still the page shown: a comment that lands after the person went elsewhere leaves them there.
  const here = useRef(true)
  useEffect(() => {
    here.current = true
    return () => {
      here.current = false
    }
  }, [])
  // A comment from the changes beside the conversation lands on it; a note from the server rides in the address.
  const commented = (landed: string) => {
    if (
      here.current &&
      landed &&
      (landed.split("#")[0] !== page.Path || search !== "")
    )
      navigate(landed)
  }
  const [detail, setDetail] = useChatDetail(page.Me)
  const openFile = (href: string, name: string) => {
    if (!wide()) return false
    setFiles((open) =>
      open.some((file) => file.href === href) ? open : [...open, { href, name }]
    )
    setCurrent(href)
    return true
  }
  const conversation: Conversation = {
    page,
    admin,
    answer: (name) => composer.current?.answer(name),
    openFile,
    // A reply is stopped over the socket when it is up, and by its form when it is not, or when the socket could not.
    stop: (ref, form) => {
      void live.stop(ref).then((stopped) => {
        if (!stopped) void forms.send(form)
      })
    },
    send: forms.send,
    submit: forms.submit,
    post: forms.post,
    detail,
    setDetail,
  }
  const direct = page.DirectAgent
  return (
    <ConversationContext.Provider value={conversation}>
      <div className="flex min-h-0 flex-1">
        <section
          aria-label={page.Named}
          className="grid min-h-0 min-w-0 flex-1 grid-rows-[auto_minmax(0,1fr)_auto]"
        >
          <PageBar
            title={page.Named}
            titleTestId="conversation-title"
            lead={
              direct && (
                <span
                  className="grid size-7 flex-none place-items-center overflow-hidden rounded-full bg-sunken"
                  aria-hidden="true"
                >
                  <AgentMark
                    mark={direct.Mark}
                    markDark={direct.MarkDark}
                    name={direct.Name}
                  />
                </span>
              )
            }
            crumbs={
              page.Instance.Room
                ? []
                : [
                    {
                      label: page.Agent.Name,
                      href: `/instances/${encodeURIComponent(page.Instance.ID)}`,
                    },
                  ]
            }
          >
            <ConversationActions
              here={live.here}
              onDialog={showDialog}
              onFiles={() => {
                if (!openFile(roomFilesTab, "Files"))
                  window.location.assign(
                    withBase(
                      `/instances/${encodeURIComponent(page.Instance.ID)}/files?from=${encodeURIComponent(page.Path)}`
                    )
                  )
              }}
            />
          </PageBar>
          <TurnList
            page={page}
            turns={live.turns.Turns ?? []}
            failed={forms.failed}
            onStarter={(said) => composer.current?.write(said)}
          />
          <div className="px-6 pt-2 pb-3 max-nav:px-3">
            <QueuedMessages page={page} />
            <CommentNote conversation={page.Path} />
            <ConversationComposer page={page} live={live} handle={composer} />
          </div>
        </section>
        {files.length > 0 && (
          <FilePanel
            page={page}
            open={files}
            current={current}
            onShow={setCurrent}
            onOpen={openFile}
            onSent={commented}
            onClose={(href) => {
              const left = files.filter((file) => file.href !== href)
              setFiles(left)
              if (href === current)
                setCurrent(left[left.length - 1]?.href ?? "")
            }}
            onCloseAll={() => {
              setFiles([])
              setCurrent("")
            }}
          />
        )}
      </div>
      {page.Instance.Room && (
        <>
          <MembersDialog
            open={dialog === "members"}
            onClose={() => showDialog(undefined)}
            onAdd={() => showDialog("add")}
          />
          <AddDialog
            open={dialog === "add"}
            onClose={() => showDialog(undefined)}
          />
          <GuidelinesDialog
            open={dialog === "guidelines"}
            onClose={() => showDialog(undefined)}
          />
        </>
      )}
    </ConversationContext.Provider>
  )
}
