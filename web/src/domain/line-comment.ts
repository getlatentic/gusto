import type { DiffLine } from "@/pages/work/types"

// mostQuoted is how much of a line a comment quotes: enough to find it, not a minified file's whole line.
const mostQuoted = 200

// lineComment is the message a comment on a line of a turn's changes sends: the file and line it is about, the line quoted,
// then what the person said. In a room it starts by naming the agent, so that agent is the one asked; the quoted line is the
// agent's own text, so an @ in it is kept from naming anybody else.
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
  const mention = room ? `@${agent} ` : ""
  return `${mention}About ${file}, ${where}:${quoteOf(line.Text)}\n\n${words.trim()}`
}

function quoteOf(text: string): string {
  if (text.trim() === "") return ""
  const cut = text.length > mostQuoted ? `${text.slice(0, mostQuoted)}…` : text
  return `\n> ${cut.replaceAll("@", "@‍")}`
}
