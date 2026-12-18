import { CutNote } from "@/pages/work/cut-note"
import { PatchFile } from "@/pages/work/patch-file"
import { SectionCard } from "@/pages/work/section-card"
import { plural } from "@/lib/format"
import type { TaskData } from "@/pages/work/types"

// TaskPatch is what the run changed, file by file, each folded to its name and how much it added and removed. A patch that
// changed nothing adds nothing to the page.
export function TaskPatch({ page }: { page: TaskData }) {
  const patch = page.Patch
  if (!patch) {
    return (
      <p className="m-0 text-muted-foreground" data-testid="task-no-patch">
        Nothing was recorded.
      </p>
    )
  }
  if (patch.Empty) return null
  const files = patch.Files ?? []
  return (
    <SectionCard title="What changed" testId="task-patch">
      <p className="m-0 text-xs text-muted-foreground">
        {files.length} {plural(files.length, "file")}.
      </p>
      <ul className="m-0 grid list-none divide-y p-0">
        {files.map((file, at) => (
          // A path git lists twice, as a link that became a file is, is two rows; the position tells them apart.
          <li key={`${at}:${file.Name}`} className="py-2">
            <PatchFile file={file} />
          </li>
        ))}
      </ul>
      <CutNote cut={patch} />
    </SectionCard>
  )
}
