type PictureProps = { userId: string; alt: string }

/** Someone's picture in Pocket ID. Family knows no names; without a picture it shows initials. */
export function Picture({ userId, alt }: PictureProps) {
  const id = encodeURIComponent(userId)
  return (
    <img
      src={`https://id.xdoubleu.com/api/users/${id}/profile-picture.png`}
      alt={alt}
      className="ph-no-capture size-20 shrink-0 rounded-full bg-hover object-cover"
    />
  )
}
