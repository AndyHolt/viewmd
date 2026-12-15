import { ChevronRight, FileText, Folder, House } from "lucide-react"
import { useEffect, useState } from "react"
import { Alert, AlertDescription, AlertTitle } from "./components/ui/alert"
import { Button } from "./components/ui/button"
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "./components/ui/sheet"

export type TreeEntry = {
  name: string
  path: string
} & ({ url: string } | { children: TreeEntry[] })

export type Tree = {
  entries: TreeEntry[]
  incomplete: number
}

type DirectoryProps = { tree: Tree; selectedPath?: string }
type Rescan = { status: "idle" | "running" | "failed"; run: () => void }

export function useRescan(): Rescan {
  const [status, setStatus] = useState<Rescan["status"]>("idle")

  async function run() {
    setStatus("running")
    try {
      const response = await fetch("/api/rescan", { method: "POST" })
      if (!response.ok) throw new Error(`HTTP ${response.status}`)
      window.location.reload()
    } catch {
      setStatus("failed")
    }
  }

  return { status, run }
}

export function MobileDirectory(props: DirectoryProps & { rescan: Rescan }) {
  const [open, setOpen] = useState(false)
  useEffect(() => {
    const desktop = window.matchMedia("(min-width: 64rem)")
    const closeOnDesktop = () => { if (desktop.matches) setOpen(false) }
    desktop.addEventListener("change", closeOnDesktop)
    return () => desktop.removeEventListener("change", closeOnDesktop)
  }, [])

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button className="lg:hidden">Documents</Button>
      </SheetTrigger>
      <SheetContent className="bg-card">
        <SheetTitle className="mb-5 pr-18 text-lg font-semibold">Documents</SheetTitle>
        <SheetDescription className="sr-only">Browse the Markdown files in the selected directory.</SheetDescription>
        <DirectoryNav {...props} />
      </SheetContent>
    </Sheet>
  )
}

export function DirectoryNav({ tree, selectedPath, rescan }: DirectoryProps & { rescan: Rescan }) {
  return (
    <nav aria-label="Documents" className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <a href="/" className="inline-flex min-h-9 items-center gap-2 rounded-md px-2 text-sm font-medium hover:bg-muted">
          <House aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
          Directory home
        </a>
        <Button onClick={rescan.run} disabled={rescan.status === "running"}>
          {rescan.status === "running" ? "Scanning…" : "Rescan"}
        </Button>
      </div>
      {rescan.status === "failed" && (
        <Alert variant="destructive">
          <AlertTitle>Rescan failed</AlertTitle>
          <AlertDescription>Try again or check that viewmd is still running.</AlertDescription>
        </Alert>
      )}
      {tree.incomplete > 0 && (
        <Alert>
          <AlertTitle>Incomplete directory scan</AlertTitle>
          <AlertDescription>
            {tree.incomplete === 1 ? "1 entry could not be included." : `${tree.incomplete} entries could not be included.`}
          </AlertDescription>
        </Alert>
      )}
      <div>
        <h2 className="px-2 pb-1.5 text-xs font-medium text-muted-foreground">Files</h2>
        <DocumentList entries={tree.entries} selectedPath={selectedPath} />
      </div>
    </nav>
  )
}

const treeRow = "flex min-h-8 items-start gap-2 rounded-md py-1.5 pe-2 text-sm leading-5 hover:bg-muted"
const treeIcon = "mt-0.5 size-4 shrink-0 opacity-70"

function DocumentList({ entries, selectedPath }: { entries: TreeEntry[]; selectedPath?: string }) {
  return (
    <ul className="space-y-0.5">
      {entries.map((entry) => (
        <li key={entry.path}>
          {"url" in entry ? (
            <a
              href={entry.url}
              aria-current={entry.path === selectedPath ? "page" : undefined}
              className={`${treeRow} ps-7 aria-[current=page]:bg-muted aria-[current=page]:font-semibold aria-[current=page]:text-link`}
            >
              <FileText aria-hidden="true" className={treeIcon} />
              <span className="min-w-0 wrap-anywhere">{entry.name}</span>
            </a>
          ) : (
            <details
              open={selectedPath?.startsWith(`${entry.path}/`) ?? false}
              className="[&[open]>summary>[data-tree-chevron]]:rotate-90"
            >
              <summary className={`${treeRow} cursor-pointer list-none ps-2 [&::-webkit-details-marker]:hidden`}>
                <ChevronRight aria-hidden="true" data-tree-chevron className="mt-1 size-3 shrink-0 text-muted-foreground motion-safe:transition-transform" />
                <Folder aria-hidden="true" className={treeIcon} />
                <span className="min-w-0 wrap-anywhere font-medium">{entry.name}</span>
              </summary>
              <div className="ms-3.5 mt-0.5 border-s ps-2">
                <DocumentList entries={entry.children} selectedPath={selectedPath} />
              </div>
            </details>
          )}
        </li>
      ))}
    </ul>
  )
}
