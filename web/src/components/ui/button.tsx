import type { ComponentProps } from "react"
import { cn } from "../../lib/utils"

// The outline button from shadcn/ui, using the viewer's theme and focus styles.
function Button({ className, type = "button", ...props }: ComponentProps<"button">) {
  return (
    <button
      data-slot="button"
      type={type}
      className={cn(
        "inline-flex h-9 shrink-0 items-center justify-center gap-2 rounded-md border bg-background px-3 text-sm font-medium whitespace-nowrap shadow-xs hover:bg-muted disabled:pointer-events-none disabled:opacity-50",
        className,
      )}
      {...props}
    />
  )
}

export { Button }
