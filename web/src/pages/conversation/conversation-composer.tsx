import {
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
  type FormEvent,
  type Ref,
} from "react"
import { useLocation, useNavigate } from "react-router"
import { PaperclipIcon, SquareIcon, XIcon } from "lucide-react"

import { Composer } from "@/components/chat/composer"
import { Button } from "@/components/ui/button"
import { attach, sizeWords } from "@/domain/live-room"
import { sendForm } from "@/lib/forms"
import { ChoiceSelect } from "@/pages/chat/choice-select"
import { afterSent, refusalIn } from "@/pages/conversation/comment-send"
import { MentionBox } from "@/pages/conversation/mention-box"
import type { ConversationData } from "@/pages/conversation/types"
import type { RoomLive } from "@/pages/conversation/use-room-live"
import { useHolding } from "@/pages/conversation/use-live-reply"
import { SeenReply } from "@/pages/conversation/seen-reply"
import { useRefreshConversation } from "@/pages/conversation/use-refresh-conversation"
import { withBase } from "@/lib/base"
import { SendOnceForm } from "@/components/send-once-form"

// ConversationComposer is where a person writes in a conversation. In a room, words alone go over the live socket when it is
// up; anything else (files, or no socket) is sent by the form, as is everything in a conversation with one agent.
// ComposerHandle is what the page may do to the box: answer someone by name, or write a starter in it.
export interface ComposerHandle {
  answer: (name: string) => void
  write: (said: string) => void
}

export function ConversationComposer({
  page,
  live,
  handle,
}: {
  page: ConversationData
  live: RoomLive
  handle: Ref<ComposerHandle>
}) {
  const [text, setText] = useState("")
  const box = useRef<HTMLTextAreaElement>(null)
  useImperativeHandle(handle, () => ({
    answer: (name) => {
      setText((now) => `@${name} ${now}`)
      box.current?.focus()
    },
    write: (said) => {
      setText(said)
      box.current?.focus()
    },
  }))
  const navigate = useNavigate()
  const { search } = useLocation()
  const [attached, setAttached] = useState<File[]>([])
  const [unsent, setUnsent] = useState("")
  const [sending, setSending] = useState(false)
  const room = page.Instance.Room
  // While a reply is written, Send queues the message for when it ends, and Steer takes it up now.
  const replying = !room && page.Waiting
  const refreshConversation = useRefreshConversation(page.Path)
  const refresh = () => refreshConversation()
  // here is the conversation the box is in now, so that a send that lands after the person left it does not take them back.
  const here = useRef({ path: page.Path, mounted: true })
  useEffect(() => {
    const now = here.current
    now.path = page.Path
    now.mounted = true
    return () => {
      now.mounted = false
    }
  }, [page.Path])
  const sent = (said: string, files: File[]) => {
    setText((now) => afterSent(now, said))
    setAttached((now) => now.filter((file) => !files.includes(file)))
    setUnsent("")
  }
  const send = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (sending || (!text.trim() && attached.length === 0)) return
    const said = text
    const sentFrom = page.Path
    const files = attached
    setSending(true)
    try {
      if (room && live.online && attached.length === 0) {
        await live.say(text.trim())
        sent(said, files)
      } else {
        const landed = await sendForm(
          event.currentTarget,
          attached,
          (event.nativeEvent as SubmitEvent).submitter
        )
        const why = landed ? refusalIn(landed) : ""
        if (why) {
          setUnsent(`That was not sent. ${why}`)
          return
        }
        sent(said, files)
        refresh()
        // A note from an earlier send rides in the address; landing on the page without it drops the note.
        if (
          landed &&
          here.current.mounted &&
          here.current.path === sentFrom &&
          (landed.split("#")[0] !== page.Path || search !== "")
        )
          navigate(landed)
      }
    } catch (err) {
      // Not heard: the words stay in the box, and sending again sends them under the same id.
      setUnsent(
        `That was not sent. ${err instanceof Error ? err.message : "The connection dropped; press send to try again."}`
      )
    } finally {
      setSending(false)
    }
  }
  const shownUnsent = unsent || page.Unsent
  if (page.Settings.Archived) return <Archived page={page} />
  return (
    <form
      method="post"
      action={withBase(`${page.Path}/say`)}
      encType={room ? "multipart/form-data" : undefined}
      onSubmit={send}
      className="relative mx-auto w-full max-w-208"
    >
      {replying && <SeenReply page={page} />}
      <p
        id="unsent"
        role={shownUnsent ? "alert" : undefined}
        hidden={!shownUnsent}
        className="m-0 mb-2 rounded-md bg-bad-wash px-4 py-2 text-sm text-bad"
      >
        {shownUnsent}
      </p>
      <Composer
        label={room ? "Message the room" : `Message ${page.Agent.Name}`}
        placeholder={room ? page.Hint : `Message ${page.Agent.Name}`}
        describedBy="unsent"
        autoFocus={!room}
        boxRef={box}
        text={text}
        canSend={!sending && (text.trim() !== "" || attached.length > 0)}
        sendLabel={replying ? "Queue, to send when the reply ends" : "Send"}
        onWrite={(next) => {
          setText(next)
          if (next.trim()) live.typed()
        }}
        field={
          room ? (
            <>
              {attached.length > 0 && (
                <Attached
                  files={attached}
                  onRemove={(file) =>
                    setAttached(attached.filter((each) => each !== file))
                  }
                />
              )}
              <MentionBox
                box={box}
                everyone={page.Mentions ?? []}
                label="Message the room"
                placeholder={page.Hint}
                text={text}
                onWrite={(next) => {
                  setText(next)
                  if (next.trim()) live.typed()
                }}
              />
            </>
          ) : undefined
        }
        tools={
          room ? (
            <AttachButton
              onChoose={(files) => {
                const next = attach(
                  attached,
                  files,
                  page.AttachMost,
                  page.AttachBytes
                )
                setAttached(next.kept)
                setUnsent(next.refused)
              }}
            />
          ) : !page.Several ? (
            <span className="text-xs text-muted-foreground">
              {page.Agent.Brain}
            </span>
          ) : undefined
        }
        send={
          replying && text.trim() === "" && attached.length === 0 ? (
            <StopReply page={page} onStopped={refresh} />
          ) : undefined
        }
        actions={
          <>
            {!room && page.Several && (
              <ModelChoice page={page} onChanged={refresh} />
            )}
            {replying && text.trim() !== "" && (
              <Steer page={page} disabled={sending} />
            )}
          </>
        }
      />
    </form>
  )
}

function Attached({
  files,
  onRemove,
}: {
  files: File[]
  onRemove: (file: File) => void
}) {
  return (
    <ul
      aria-label="Files attached to this message"
      className="m-0 flex list-none flex-wrap gap-1.5 p-0"
    >
      {files.map((file) => (
        <li
          key={`${file.name}-${file.size}-${file.lastModified}`}
          className="inline-flex h-7 max-w-full items-center gap-1.5 rounded-md border bg-muted pr-1 pl-2.5 text-xs"
        >
          <span className="truncate">{file.name}</span>
          <span className="flex-none text-subtle">{sizeWords(file.size)}</span>
          <Button
            type="button"
            variant="ghost"
            size="icon-xs"
            aria-label={`Remove ${file.name}`}
            onClick={() => onRemove(file)}
          >
            <XIcon />
          </Button>
        </li>
      ))}
    </ul>
  )
}

function AttachButton({ onChoose }: { onChoose: (files: File[]) => void }) {
  return (
    <label
      className="grid size-8 flex-none cursor-pointer place-items-center rounded-full text-muted-foreground hover:bg-hover hover:text-foreground has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring [&>svg]:size-4.5"
      title="Attach files"
    >
      <PaperclipIcon aria-hidden="true" />
      <span className="sr-only">Attach files</span>
      <input
        className="sr-only"
        type="file"
        multiple
        onChange={(event) => {
          onChoose([...(event.currentTarget.files ?? [])])
          event.currentTarget.value = ""
        }}
      />
    </label>
  )
}

// ModelChoice changes the model the conversation's agent uses from its next turn.
function ModelChoice({
  page,
  onChanged,
}: {
  page: ConversationData
  onChanged: () => void
}) {
  return (
    <ChoiceSelect
      label="Model"
      choices={page.Models ?? []}
      value={page.Instance.Model}
      onChoose={(model) => {
        const form = document.createElement("form")
        form.method = "post"
        form.action = withBase(
          `/instances/${encodeURIComponent(page.Instance.ID)}/model`
        )
        for (const [name, value] of [
          ["model", model],
          ["back", page.Path],
        ]) {
          const field = document.createElement("input")
          field.name = name
          field.value = value
          form.append(field)
        }
        void sendForm(form).then(onChanged, onChanged)
      }}
    />
  )
}

// Steer sends the message now instead of after the reply: no agent here takes a message in the middle of a reply, so the reply
// is stopped and the message starts at once in the same session, which keeps what the reply did.
// While nothing replies here yet, the message goes first and nothing is stopped, which its title says as the live state has it.
function Steer({
  page,
  disabled,
}: {
  page: ConversationData
  disabled: boolean
}) {
  const waiting = useHolding(page) !== ""
  return (
    <Button
      type="submit"
      name="now"
      value="1"
      variant="outline"
      size="xs"
      className="rounded-full"
      data-testid="steer"
      disabled={disabled}
      title={
        waiting
          ? "Send this first, before what waits. Nothing is replying here yet."
          : "Stop the reply and send this now. The agent keeps what it did."
      }
    >
      Steer
    </Button>
  )
}

// StopReply stops the reply being written. It stands where Send does while the box is empty.
function StopReply({
  page,
  onStopped,
}: {
  page: ConversationData
  onStopped: () => void
}) {
  const [problem, setProblem] = useState("")
  return (
    <>
      {problem && (
        <span role="alert" className="mr-2 text-xs text-bad">
          {problem}
        </span>
      )}
      <Button
        type="button"
        size="icon-sm"
        className="rounded-full"
        aria-label="Stop"
        title="Stop"
        onClick={() => {
          const form = document.createElement("form")
          form.method = "post"
          form.action = withBase(
            `/jobs/${encodeURIComponent(page.Latest)}/stop`
          )
          const back = document.createElement("input")
          back.name = "back"
          back.value = page.Path
          form.append(back)
          setProblem("")
          void sendForm(form).then(
            (landed) => {
              const why = landed ? refusalIn(landed) : ""
              if (why) setProblem(`Not stopped: ${why}`)
              onStopped()
            },
            (error: Error) => {
              setProblem(`Not stopped: ${error.message}`)
              onStopped()
            }
          )
        }}
      >
        <SquareIcon className="fill-current" />
      </Button>
    </>
  )
}

// Archived says nobody can say anything in the room until an admin brings it back, and offers that to one who can.
function Archived({ page }: { page: ConversationData }) {
  return (
    <div
      data-testid="archived"
      className="mx-auto flex w-full max-w-208 items-center gap-3 rounded-md border bg-sunken py-3 pr-3 pl-5 text-sm text-muted-foreground max-nav:flex-wrap"
    >
      <span className="min-w-0 flex-1">
        This room is archived. Nobody can say anything in it until an admin
        brings it back.
      </span>
      {page.Settings.Runs && (
        <SendOnceForm
          method="post"
          action={withBase(
            `/rooms/${encodeURIComponent(page.Instance.ID)}/archive`
          )}
          className="m-0"
        >
          <input type="hidden" name="archive" value="off" />
          <Button
            type="submit"
            variant="outline"
            size="sm"
            data-testid="unarchive"
          >
            Unarchive
          </Button>
        </SendOnceForm>
      )}
    </div>
  )
}
