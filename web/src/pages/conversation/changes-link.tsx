import { GitCompareArrowsIcon } from "lucide-react"
import { useNavigate } from "react-router"

import { withBase } from "@/lib/base"
import { plural } from "@/lib/format"
import type { TurnChangesLink } from "@/pages/conversation/types"

// ChangesLink opens what a reply changed as a diff: beside the conversation on a wide window, else as a page of its own. Its
// tab is named after what the reply was asked, since several replies' changes can be open at once.
export function ChangesLink({
  changes,
  said,
  onOpen,
}: {
  changes: TurnChangesLink
  said: string
  onOpen: (href: string, name: string) => boolean
}) {
  const navigate = useNavigate()
  return (
    <a
      href={withBase(changes.Href)}
      data-testid="turn-changes-link"
      className="col-start-2 mt-2 inline-flex w-fit items-center gap-2 text-xs text-muted-foreground no-underline hover:text-foreground [&>svg]:size-4"
      onClick={(event) => {
        // Where it is not opened beside the conversation it is a page of the app, which keeps what the box holds.
        if (
          event.metaKey ||
          event.ctrlKey ||
          event.shiftKey ||
          event.button !== 0
        )
          return
        event.preventDefault()
        if (!onOpen(changes.Href, `Changes: ${said}`)) navigate(changes.Href)
      }}
    >
      <GitCompareArrowsIcon aria-hidden="true" />
      {changes.UnrecordedAll ? (
        <span className="text-bad">Changes not recorded</span>
      ) : (
        <ChangedCounts changes={changes} />
      )}
      {changes.LeftOut > 0 && (
        <span>
          <span className="sr-only">, </span>
          {changes.LeftOut} more {plural(changes.LeftOut, "file")} left out as
          brought
        </span>
      )}
      {changes.Unrecorded > 0 && !changes.UnrecordedAll && (
        <span className="text-bad">
          <span className="sr-only">, </span>
          {changes.Unrecorded} {plural(changes.Unrecorded, "path")} not recorded
        </span>
      )}
      {changes.AlsoBrought > 0 && (
        <span>
          <span className="sr-only">, </span>
          {changes.AlsoBrought} {plural(changes.AlsoBrought, "file")} also
          changed by what was brought
        </span>
      )}
    </a>
  )
}

// ChangedCounts is how many files a reply changed, and the lines it added and removed.
function ChangedCounts({ changes }: { changes: TurnChangesLink }) {
  return (
    <>
      <span>
        Changes in {changes.Files} {plural(changes.Files, "file")}
      </span>
      <span className="text-ok">
        +{changes.Added}
        <span className="sr-only"> lines added,</span>
      </span>
      <span className="text-bad">
        −{changes.Removed}
        <span className="sr-only"> lines removed</span>
      </span>
    </>
  )
}
