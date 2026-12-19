import type { ConversationData } from "@/pages/conversation/types"
import { useHolding } from "@/pages/conversation/use-live-reply"

// SeenReply tells the server which reply the person saw being written when they send a message now, so only that one is
// stopped: none while the conversation's turn still waits for the agent.
export function SeenReply({ page }: { page: ConversationData }) {
  const seen = useHolding(page) === "" ? page.Latest : ""
  return <input type="hidden" name="running" value={seen} />
}
