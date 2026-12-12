import { useState } from "react"
import type { FormEvent } from "react"

import { Loading } from "@/components/controls"
import { Button } from "@/components/ui/button"
import { lineComment } from "@/domain/line-comment"
import { dataOf, useData, useRefreshAll } from "@/lib/api"
import { withBase } from "@/lib/base"
import { plural } from "@/lib/format"
import { sendForm } from "@/lib/forms"
import type { ChangesData } from "@/pages/conversation/types"
import { CutNote } from "@/pages/work/cut-note"
import { PatchFile } from "@/pages/work/patch-file"
import type { DiffLine } from "@/pages/work/types"

// isChangesHref is whether an address beside a conversation is a turn's changes rather than a file.
export const isChangesHref = (href: string) => href.includes("/changes/")

// openedAll is how many files are drawn open; a turn that changed more is listed folded, to open one at a time.
const openedAll = 8

// TurnChanges is what one turn changed, file by file, with a box on each line to tell the agent about it. A comment is sent
// to the conversation as a message; onSent is given where the server sent the person, which carries a note when it refused.
export function TurnChanges({
  href,
  onSent,
}: {
  href: string
  onSent: (landed: string) => void
}) {
  const loaded = useData<ChangesData>(`/app/api${href}`)
  const page = dataOf(loaded)
  if (!page) return <Loading loaded={loaded}>{() => null}</Loading>
  return <Changes page={page} onSent={onSent} />
}

interface Target {
  file: string
  line: DiffLine
  key: string
}

function Changes({
  page,
  onSent,
}: {
  page: ChangesData
  onSent: (landed: string) => void
}) {
  const [target, setTarget] = useState<Target | null>(null)
  const [sent, setSent] = useState(false)
  const files = page.Patch?.Files ?? []
  return (
    <div className="grid gap-3" data-testid="turn-changes">
      <Summary page={page} files={files.length} />
      {sent && (
        <p role="status" className="m-0 text-sm text-muted-foreground">
          Sent to {page.Agent}. It is in the conversation.
        </p>
      )}
      <ul className="m-0 grid list-none divide-y p-0">
        {files.map((file) => (
          <li key={file.Name} className="py-2">
            <PatchFile
              file={file}
              open={files.length <= openedAll}
              comments={{
                open: target?.file === file.Name ? target.key : "",
                onComment: (line, key) => {
                  setSent(false)
                  setTarget({ file: file.Name, line, key })
                },
                box: target && (
                  <CommentBox
                    page={page}
                    target={target}
                    onCancel={() => setTarget(null)}
                    onSent={(landed) => {
                      setTarget(null)
                      setSent(true)
                      onSent(landed)
                    }}
                  />
                ),
              }}
            />
          </li>
        ))}
      </ul>
      {page.Patch && <CutNote cut={page.Patch} />}
    </div>
  )
}

// Summary says what the turn was asked and how much it changed, or why there is nothing to show.
function Summary({ page, files }: { page: ChangesData; files: number }) {
  if (!page.Patch) {
    return (
      <p className="m-0 text-muted-foreground">
        {page.Done
          ? "Nothing was recorded."
          : "The reply is still being written."}
      </p>
    )
  }
  return (
    <div className="grid gap-1">
      <blockquote className="m-0 line-clamp-3 border-l-2 pl-3 text-sm text-muted-foreground">
        {page.Said}
      </blockquote>
      <p className="m-0 text-xs text-muted-foreground">
        {files === 0
          ? "This reply changed no files."
          : `${files} ${plural(files, "file")} changed in this reply.`}
        {page.Own &&
          " Files a pull or merge brought in are left out, and so are their changes to files it also edited."}
      </p>
    </div>
  )
}

// CommentBox is what the person says about a line, sent to the agent as a message quoting the file and the line.
function CommentBox({
  page,
  target,
  onCancel,
  onSent,
}: {
  page: ChangesData
  target: Target
  onCancel: () => void
  onSent: (landed: string) => void
}) {
  const [words, setWords] = useState("")
  const [sending, setSending] = useState(false)
  const [failure, setFailure] = useState("")
  const refresh = useRefreshAll()
  const said = lineComment(
    target.file,
    target.line,
    words,
    page.Agent,
    page.Room
  )
  const send = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (sending || !words.trim()) return
    setSending(true)
    try {
      const landed = await sendForm(event.currentTarget)
      refresh()
      onSent(landed)
    } catch (err) {
      setFailure(
        `That was not sent. ${err instanceof Error ? err.message : "Try again."}`
      )
    } finally {
      setSending(false)
    }
  }
  return (
    <form
      method="post"
      action={withBase(`${page.Conversation}/say`)}
      encType={page.Room ? "multipart/form-data" : undefined}
      onSubmit={send}
      className="grid gap-2"
    >
      <input type="hidden" name="said" value={said} />
      <textarea
        aria-label={`Tell ${page.Agent} about this line`}
        placeholder={`Tell ${page.Agent} about this line`}
        autoFocus
        rows={3}
        value={words}
        onChange={(event) => setWords(event.target.value)}
        className="w-full resize-y rounded-md border border-input bg-background px-3 py-2 text-sm"
      />
      {failure && (
        <p role="alert" className="m-0 text-sm text-bad">
          {failure}
        </p>
      )}
      <div className="flex gap-2">
        <Button type="submit" size="sm" disabled={sending || !words.trim()}>
          Send to {page.Agent}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  )
}
