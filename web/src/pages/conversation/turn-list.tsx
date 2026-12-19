import { useMemo } from "react"

import { Notice } from "@/components/page"
import { pending, typingWords } from "@/domain/live-room"
import { useArrivals } from "@/motion/use-arrivals"
import { RunningReply } from "@/pages/conversation/running-reply"
import { TurnItem } from "@/pages/conversation/turn-item"
import type { ConversationData, TurnView } from "@/pages/conversation/types"
import { useFollowEnd } from "@/pages/conversation/use-follow-end"
import { useRoomProgress } from "@/pages/conversation/use-live-reply"
import { useTypists } from "@/pages/conversation/use-room-live"
import { withBase } from "@/lib/base"

// TurnList is the conversation so far, newest last. It opens at the end, and stays there as turns come in and as a reply being
// written grows, unless the person has scrolled up to read.
export function TurnList({
  page,
  turns,
  failed,
  onStarter,
}: {
  page: ConversationData
  turns: TurnView[]
  failed: string
  onStarter: (said: string) => void
}) {
  const { region, content, onScroll } = useFollowEnd()
  useArrivals(
    region,
    turns.map((turn) => turn.ID)
  )
  const progress = useRoomProgress(page, page.Instance.Room && pending(turns))
  const running = !page.Instance.Room && page.Waiting
  // The reply being written is drawn in its own turn, under the agent's name, when that turn is on the page.
  const writing = running
    ? turns.find((turn) => turn.ID === page.Latest)
    : undefined
  const replying = writing?.ID ?? ""
  const since = writing?.Started ? writing.Started * 1000 : undefined
  const live = useMemo(
    () => <RunningReply page={page} inTurn since={since} />,
    [page, since]
  )
  return (
    <div
      ref={region}
      role="region"
      aria-label="Conversation"
      tabIndex={0}
      className="relative overflow-y-auto px-6 py-8 focus-visible:-outline-offset-2 max-nav:px-4 max-nav:py-6"
      onScroll={onScroll}
    >
      <div ref={content} className="mx-auto max-w-208">
        {failed && <Notice>{failed}</Notice>}
        {turns.length > 0 ? (
          <ol aria-label="Messages" className="m-0 list-none p-0">
            {turns.map((turn) => (
              <li key={turn.ID} data-arrive-id={turn.ID}>
                <TurnItem
                  turn={turn}
                  progress={progress[turn.ID]}
                  live={turn.ID === replying ? live : undefined}
                />
              </li>
            ))}
          </ol>
        ) : (
          !running && <Empty page={page} onStarter={onStarter} />
        )}
        {running && !replying && <RunningReply page={page} />}
        {page.Stream && <TypingLine room={page.Instance.ID} />}
      </div>
    </div>
  )
}

// TypingLine says who else is typing in a room. It follows the time on its own, so the list above is not drawn again for it.
function TypingLine({ room }: { room: string }) {
  const words = typingWords(useTypists(room))
  return (
    <>
      <p
        className="m-0 mt-2 h-5 text-xs text-subtle"
        aria-hidden="true"
        data-testid="typing"
      >
        {words}
      </p>
      <p className="sr-only" role="status">
        {words}
      </p>
    </>
  )
}

// Empty is a conversation with nothing said in it: what it is for, and a few things to start with.
function Empty({
  page,
  onStarter,
}: {
  page: ConversationData
  onStarter: (said: string) => void
}) {
  const direct = page.DirectAgent
  const heading = page.Instance.Room
    ? direct
      ? direct.Name
      : page.Instance.Title
    : "How can I help?"
  return (
    <section
      aria-label="Getting started"
      className="grid justify-items-center gap-6 pt-16 pb-8 text-center"
    >
      <h2 className="m-0 text-xl font-semibold">{heading}</h2>
      {page.Instance.Room && <RoomGreeting page={page} />}
      {(page.Starters ?? []).length > 0 && (
        <ul
          aria-label="Ways to start"
          className="m-0 grid w-full list-none grid-cols-[repeat(auto-fit,minmax(14rem,1fr))] gap-3 p-0"
        >
          {page.Starters!.map((said) => (
            <li key={said}>
              <button
                type="button"
                className="w-full cursor-pointer rounded-md border bg-surface px-4 py-3 text-left text-sm hover:border-input"
                onClick={() => onStarter(said)}
              >
                {said}
              </button>
            </li>
          ))}
        </ul>
      )}
    </section>
  )
}

function RoomGreeting({ page }: { page: ConversationData }) {
  const direct = page.DirectAgent
  if (direct) {
    return (
      <p className="m-0 max-w-128 text-sm text-muted-foreground">
        Your own conversation with {direct.Name}. It answers everything you say
        here.
      </p>
    )
  }
  if ((page.Members?.RoomAgents ?? 0) > 0) {
    return (
      <p className="m-0 max-w-128 text-sm text-muted-foreground">
        Mention an agent with @ and its name to ask it something. Everybody in
        the room sees what it says.
      </p>
    )
  }
  return (
    <p className="m-0 max-w-128 text-sm text-muted-foreground">
      This room has no agents yet.{" "}
      <a
        className="font-medium text-foreground underline"
        href={withBase(`${page.Path}?add=1`)}
      >
        Add one
      </a>{" "}
      to start.
    </p>
  )
}
