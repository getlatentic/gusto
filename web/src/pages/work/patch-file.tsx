import { memo } from "react"
import type { ReactNode } from "react"
import { MessageSquarePlusIcon } from "lucide-react"

import { Disclosure } from "@/pages/work/disclosure"
import { cn } from "@/lib/utils"
import type { DiffFile, DiffLine } from "@/pages/work/types"

// LineComments lets a reader comment on a line of the patch: open is the key of the line whose box is open, and box the box.
export interface LineComments {
  // file is the name of the file the lines are in, which each line's button names.
  file: string
  open: string
  box: ReactNode
  onComment: (line: DiffLine, key: string) => void
}

// PatchFile is one file of a patch, folded to its name and how much it added and removed, open to its hunks. With comments,
// each line offers a box to say something about it.
export function PatchFile({
  file,
  open,
  comments,
}: {
  file: DiffFile
  open?: boolean
  comments?: LineComments
}) {
  const hunks = file.Hunks ?? []
  return (
    <Disclosure
      testId="patch-file"
      open={open}
      summary={
        <span className="flex min-w-0 items-center gap-3 text-foreground">
          <code className="min-w-0 text-xs wrap-anywhere">{file.Name}</code>
          <span className="text-xs text-ok">+{file.Added}</span>
          <span className="text-xs text-bad">−{file.Removed}</span>
        </span>
      }
    >
      {(file.Meta ?? []).map((meta, at) => (
        <div
          key={`${at}:${meta}`}
          className="font-mono text-xs text-muted-foreground"
        >
          {meta}
        </div>
      ))}
      {file.Binary && (
        <p className="m-0 mt-2 text-muted-foreground">
          A binary file, so its contents are not shown here.
        </p>
      )}
      {hunks.length > 0 && (
        <div className="mt-2 overflow-x-auto rounded-sm border">
          <table className="w-full font-mono text-xs leading-[1.55]">
            <thead className="sr-only">
              <tr>
                <th scope="col">Line before</th>
                <th scope="col">Line after</th>
                {comments && <th scope="col">Comment</th>}
                <th scope="col">Text</th>
              </tr>
            </thead>
            <tbody>
              {hunks.map((hunk, at) => (
                <HunkRows
                  key={`${hunk.Header}-${at}`}
                  hunk={hunk}
                  at={at}
                  comments={comments}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Disclosure>
  )
}

// lineWords names a line of a diff as a person hears it read: what happened to it, and its number on the side it is on.
export function lineWords(line: DiffLine): string {
  if (line.Kind === "removed") return `removed line ${line.Old}`
  if (line.Kind === "added") return `added line ${line.New}`
  return `unchanged line ${line.New}`
}

const number =
  "w-[1%] min-w-10 px-2 text-right align-top text-subtle select-none"
const code = "px-2 align-top whitespace-pre"

function HunkRows({
  hunk,
  at,
  comments,
}: {
  hunk: NonNullable<DiffFile["Hunks"]>[number]
  at: number
  comments?: LineComments
}) {
  const columns = comments ? 4 : 3
  return (
    <>
      <tr className="bg-muted text-muted-foreground">
        <td className={number} />
        <td className={number} />
        <td className={code} colSpan={columns - 2}>
          {hunk.Header}
        </td>
      </tr>
      {(hunk.Lines ?? []).map((line, index) => {
        const key = `${at}-${index}`
        return (
          <LineRow
            key={key}
            line={line}
            lineKey={key}
            columns={columns}
            file={comments?.file}
            onComment={comments?.onComment}
            box={comments?.open === key ? comments.box : undefined}
          />
        )
      })}
    </>
  )
}

// LineRow is one line of a hunk, with its comment button when file is given, and its comment box under it when box is. Each
// is drawn again only when its own props change, so typing in one line's box leaves the file's other lines alone.
const LineRow = memo(function LineRow({
  line,
  lineKey,
  columns,
  file,
  onComment,
  box,
}: {
  line: DiffLine
  lineKey: string
  columns: number
  file?: string
  onComment?: LineComments["onComment"]
  box?: ReactNode
}) {
  const open = box !== undefined
  return (
    <>
      <tr
        data-kind={line.Kind}
        className={cn(
          "group",
          line.Kind === "added" && "bg-ok-wash",
          line.Kind === "removed" && "bg-bad-wash"
        )}
      >
        <td className={number}>{line.Old || ""}</td>
        <td className={number}>{line.New || ""}</td>
        {onComment && (
          <td className="w-[1%] px-0.5 align-top">
            {line.Kind !== "note" && (
              <button
                type="button"
                aria-label={`Comment on ${file} ${lineWords(line)}`}
                aria-expanded={open}
                title="Comment on this line"
                className="grid size-5 cursor-pointer place-items-center rounded-sm border-0 bg-transparent text-subtle opacity-0 group-hover:opacity-100 hover:bg-muted hover:text-foreground focus-visible:opacity-100 [&>svg]:size-3.5 [@media(hover:none)]:opacity-100"
                data-comment={lineKey}
                onClick={() => onComment(line, lineKey)}
              >
                <MessageSquarePlusIcon aria-hidden="true" />
              </button>
            )}
          </td>
        )}
        <td className={code}>
          {(line.Kind === "added" || line.Kind === "removed") && (
            <span className="sr-only">{line.Kind}: </span>
          )}
          {line.Text}
        </td>
      </tr>
      {open && (
        <tr>
          <td colSpan={columns} className="border-y bg-surface p-3 font-sans">
            {box}
          </td>
        </tr>
      )}
    </>
  )
})
