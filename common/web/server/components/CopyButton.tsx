import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'

interface CopyButtonProps {
  /** Id of the read-only field whose value is copied. */
  target: string
  className?: string
}

/** Copies the value of a read-only field; hydration adds the click. */
export function CopyButton({ target, className }: CopyButtonProps) {
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), 2000)
    return () => clearTimeout(timer)
  }, [copied])

  async function copy() {
    const field = document.getElementById(target)
    if (!(field instanceof HTMLInputElement || field instanceof HTMLTextAreaElement)) return
    try {
      await navigator.clipboard.writeText(field.value)
      setCopied(true)
    } catch {
      // The browser refused the clipboard; the field can still be copied by hand.
    }
  }

  return (
    <Button
      type="button"
      variant="secondary"
      className={className}
      data-copy-target={target}
      onClick={() => void copy()}
    >
      {copied ? 'Copied' : 'Copy'}
    </Button>
  )
}
