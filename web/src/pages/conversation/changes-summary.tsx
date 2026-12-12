import { Button } from "@/components/ui/button"
import { plural } from "@/lib/format"
import type { ChangesData } from "@/pages/conversation/types"

// Summary says what the turn was asked and how much it changed, or why there is nothing to show. When the turn's own changes are
// shown, it names the files the whole difference also has, which the agent's repository says a pull brought, and offers the
// whole difference, since that repository is the agent's to write.
export function Summary({
  page,
  listed,
  onWhole,
}: {
  page: ChangesData
  listed: number
  onWhole: () => void
}) {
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
        {page.Files === 0
          ? "This reply changed no files."
          : `${page.Files} ${plural(page.Files, "file")} changed in this reply.`}
        {listed < page.Files && ` The first ${listed} are shown.`}
        {page.Agent === "" &&
          " The agent that made these changes has left the room, so nobody can be asked about them."}
      </p>
      {page.Split && <WholeOrOwn page={page} onWhole={onWhole} />}
    </div>
  )
}

function WholeOrOwn({
  page,
  onWhole,
}: {
  page: ChangesData
  onWhole: () => void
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
    <>{` ${label}: ${names.join(", ")}${more > 0 ? ` and ${more} more` : ""}.`}</>
  )
}
