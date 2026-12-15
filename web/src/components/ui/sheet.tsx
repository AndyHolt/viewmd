import type { ComponentProps } from "react"
import * as Dialog from "@radix-ui/react-dialog"
import { cn } from "../../lib/utils"
import { Button } from "./button"

const Sheet = Dialog.Root
const SheetTrigger = Dialog.Trigger
const SheetTitle = Dialog.Title
const SheetDescription = Dialog.Description

function SheetContent({ className, children, ...props }: ComponentProps<typeof Dialog.Content>) {
  return (
    <Dialog.Portal>
      {/* Use CSS for the overlay and scroll lock. Radix Overlay injects an
          inline scroll-lock stylesheet, which the viewer's CSP blocks. */}
      <div aria-hidden="true" className="pointer-events-auto fixed inset-0 z-40 bg-black/50" />
      <Dialog.Content
        data-slot="sheet-content"
        className={cn(
          "fixed inset-y-0 left-0 z-50 w-[min(22rem,90vw)] overflow-y-auto border-r bg-background p-4 shadow-lg",
          className,
        )}
        {...props}
      >
        <Dialog.Close asChild>
          <Button className="absolute top-4 right-4">Close</Button>
        </Dialog.Close>
        {children}
      </Dialog.Content>
    </Dialog.Portal>
  )
}

export { Sheet, SheetTrigger, SheetContent, SheetTitle, SheetDescription }
