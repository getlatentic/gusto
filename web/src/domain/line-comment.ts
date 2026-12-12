import type { DiffLine } from "@/pages/work/types"

// lineComment is the message a comment on a line of a turn's changes sends: the file and line it is about, the line quoted,
// then what the person said. In a room it starts by naming the agent, so that agent is the one asked.
export function lineComment(
  file: string,
  line: DiffLine,
  words: string,
  agent: string,
  room: boolean
): string {
  const where =
    line.Kind === "removed"
      ? `the line ${line.Old} it removed`
      : `line ${line.New}`
  const quoted = line.Text.trim() === "" ? "" : `\n> ${line.Text}`
  const mention = room ? `@${agent} ` : ""
  return `${mention}About ${file}, ${where}:${quoted}\n\n${words.trim()}`
}
