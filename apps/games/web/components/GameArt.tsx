import { Artwork } from '@/components/ui/artwork'
import { capsuleSrcSet, headerFallback } from '../lib/artwork'

interface GameArtProps {
  name: string
  imageUrl: string
  smallCapsuleUrl: string
  headerUrl: string
  eager?: boolean
}

/** A game's picture from the store. */
export function GameArt({ name, imageUrl, smallCapsuleUrl, headerUrl, eager }: GameArtProps) {
  return (
    <Artwork
      src={imageUrl || headerUrl}
      srcSet={capsuleSrcSet(imageUrl, smallCapsuleUrl) || undefined}
      fallbackSrc={headerFallback(imageUrl, headerUrl)}
      title={name}
      size="wide"
      eager={eager}
    />
  )
}
