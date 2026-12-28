import { Artwork } from '@/components/ui/artwork'

interface CoverProps {
  title: string
  /** The address of the picture, if there is one. */
  src?: string
  size?: 'sm' | 'md' | 'lg'
}

/** The API's address of a cover is a page of ours; other sites have their own. */
const addressOf = (src: string) => src.replace(/^\/books\/api\/cover\//, '/cover/')

/** The cover of a book, or the first letters of its title. */
export const Cover = ({ title, src = '', size = 'md' }: CoverProps) => (
  <Artwork src={addressOf(src)} title={title} initials={2} size={size} />
)
