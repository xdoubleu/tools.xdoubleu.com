import { SHORTCUTS } from '@/lib/todos/keymap'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'

type ShortcutsSheetProps = {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Lists the keyboard shortcuts; opened with `?`. */
export default function ShortcutsSheet({ open, onOpenChange }: ShortcutsSheetProps) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Keyboard shortcuts</DialogTitle>
          <DialogClose />
        </DialogHeader>
        <dl className="space-y-2 text-sm">
          {SHORTCUTS.map((s) => (
            <div key={s.keys} className="flex items-center justify-between gap-4">
              <dt className="text-fg">{s.label}</dt>
              <dd>
                <kbd className="rounded-md border border-border bg-hover px-1.5 py-0.5 font-mono text-xs text-muted">
                  {s.keys}
                </kbd>
              </dd>
            </div>
          ))}
        </dl>
      </DialogContent>
    </Dialog>
  )
}
