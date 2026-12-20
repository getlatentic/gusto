import { Button } from "@/components/ui/button"
import { plural } from "@/lib/format"
import type { ChangesData } from "@/pages/conversation/types"

const unaskedWords = {
  left: "The agent that made these changes has left the room, so nobody can be asked about them.",
  waiting:
    "The agent that made these changes is waiting to be accepted into the room again, so it cannot be asked about them yet.",
  archived:
    "The room is archived, so nobody can be asked about these changes until an admin brings it back.",
}

// filesWords says how many files the reply changed, as far as the record tells: nothing, when it holds nothing of the folder.
function filesWords(page: ChangesData): string {
  if (page.UnstagedAll) return ""
  if (page.Files === 0) return "This reply changed no files."
  return `${page.Files} ${plural(page.Files, "file")} changed in this reply.`
}

// Summary says what the turn was asked and how much it changed, or why there is nothing to show. When the turn's own changes are
// shown, it names the files the whole difference also has, which the agent's repository says a pull brought, and offers the
// whole difference, since that repository is the agent's to write.
export function Summary({
  page,
  listed,
  onWhole,
  focusToggle,
}: {
  page: ChangesData
  listed: number
  onWhole: () => void
  focusToggle: boolean
}) {
  if (!page.Patch) {
    return (
      <div className="grid gap-1">
        <p className="m-0 text-muted-foreground">
          {page.Done
            ? "Nothing was recorded."
            : "The reply is still being written."}
        </p>
        <NotRecorded page={page} />
      </div>
    )
  }
  return (
    <div className="grid gap-1">
      <blockquote className="m-0 line-clamp-3 border-l-2 pl-3 text-sm text-muted-foreground">
        {page.Said}
      </blockquote>
      <p className="m-0 text-xs text-muted-foreground">
        {filesWords(page)}
        {listed < page.Files && ` The first ${listed} are shown.`}
        {page.Unasked && ` ${unaskedWords[page.Unasked]}`}
      </p>
      {page.Split && (
        <WholeOrOwn page={page} onWhole={onWhole} focus={focusToggle} />
      )}
      <NotRecorded page={page} />
    </div>
  )
}

// NotRecorded names the paths git could not record, whether or not a patch was written for the rest.
function NotRecorded({ page }: { page: ChangesData }) {
  if (page.UnstagedCount <= 0) return null
  return (
    <p className="m-0 text-xs text-bad">
      {page.UnstagedAll
        ? "Git could not record the folder at all, so these changes show nothing of it."
        : "Git could not record everything in the folder, so these changes may be missing some."}
      <Named
        label={page.UnstagedAll ? "Because of" : "Not recorded"}
        names={page.Unstaged}
        count={page.UnstagedCount}
      />
    </p>
  )
}

function WholeOrOwn({
  page,
  onWhole,
  focus,
}: {
  page: ChangesData
  onWhole: () => void
  focus: boolean
}) {
  return (
    <p className="m-0 text-xs text-muted-foreground">
      {page.Own
        ? "What a pull or merge brought in is left out, as the agent's repository tells it."
        : "This is everything the folder ended with that it did not start with, a pull's changes included."}
      {page.Own && (
        <>
          <Named
            label="Left out"
            names={page.LeftOut}
            count={page.LeftOutCount}
          />
          <Named
            label="Also changed by what was brought, so look at them whole"
            names={page.AlsoBrought}
            count={page.AlsoBroughtCount}
          />
        </>
      )}{" "}
      <Button
        type="button"
        variant="link"
        size="sm"
        className="h-auto p-0 text-xs"
        autoFocus={focus}
        onClick={onWhole}
      >
        {page.Own
          ? "Show everything that changed"
          : "Show only this reply's changes"}
      </Button>
    </p>
  )
}

// Named lists some files under a label, saying how many more there are.
function Named({
  label,
  names,
  count,
}: {
  label: string
  names: string[]
  count: number
}) {
  if (count === 0) return null
  const more = count - names.length
  return (
    <>
      {` ${label}: `}
      {names.map((name, at) => (
        <span key={`${at}:${name}`}>
          {at > 0 && ", "}
          {/* A name is the agent's text, so bidi controls in it are kept from reordering the names after it. */}
          <bdi>{name}</bdi>
        </span>
      ))}
      {`${more > 0 ? ` and ${more} more` : ""}.`}
    </>
  )
}
