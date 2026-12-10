import { ListChecksIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { chatDetails, isChatDetail } from "@/domain/chat-detail"
import { useConversation } from "@/pages/conversation/conversation-context"

// DetailMenu chooses how much of an agent's work the conversation shows the person reading, from every step to the answer alone.
export function DetailMenu() {
  const { detail, setDetail } = useConversation()
  const chosen = chatDetails.find((each) => each.value === detail)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            variant="ghost"
            size="sm"
            className="max-sm:[&>span]:sr-only"
            data-testid="detail-menu"
            title="What to show"
          />
        }
      >
        <ListChecksIcon /> <span>{chosen?.label}</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-72">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Show</DropdownMenuLabel>
          <DropdownMenuRadioGroup
            value={detail}
            onValueChange={(value) => isChatDetail(value) && setDetail(value)}
          >
            {chatDetails.map((each) => (
              <DropdownMenuRadioItem
                key={each.value}
                value={each.value}
                closeOnClick
                className="items-start"
              >
                <span className="grid gap-0.5">
                  <span>{each.label}</span>
                  <span className="text-xs text-muted-foreground">
                    {each.hint}
                  </span>
                </span>
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
