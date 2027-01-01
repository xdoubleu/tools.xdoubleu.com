import { useState } from 'react'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogHeader,
  DialogTitle
} from '@/components/ui/dialog'

interface Zoom {
  src: string
  alt: string
}

interface ArticleBodyProps {
  html: string
}

/** The article's text, with a tap on a picture opening it larger. */
export function ArticleBody({ html }: ArticleBodyProps) {
  const [zoom, setZoom] = useState<Zoom | null>(null)
  return (
    <>
      <article
        className="prose max-w-none overflow-x-auto text-fg wrap-anywhere [contain:content] [&_img]:cursor-zoom-in"
        onClick={(event) => {
          const target = event.target
          if (!(target instanceof HTMLImageElement)) return
          event.preventDefault()
          setZoom({ src: target.currentSrc || target.src, alt: target.alt })
        }}
        dangerouslySetInnerHTML={{ __html: html }}
      />
      <Dialog
        open={zoom !== null}
        onOpenChange={(open) => {
          if (!open) setZoom(null)
        }}
      >
        <DialogContent side="center" className="max-w-3xl">
          <DialogHeader>
            <DialogTitle>{zoom?.alt || 'Image'}</DialogTitle>
            <DialogClose aria-label="Close image" />
          </DialogHeader>
          {zoom && (
            <img
              src={zoom.src}
              alt={zoom.alt}
              className="max-h-[75dvh] w-full rounded-lg object-contain"
            />
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
