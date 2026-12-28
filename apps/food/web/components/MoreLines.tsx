import { Button } from '@/components/ui/button'

/**
 * Asks for more empty lines and keeps what is filled in. It comes after the button that
 * saves: Enter presses the first one.
 */
export const MoreLines = () => (
  <Button
    type="submit"
    name="intent"
    value="more"
    formAction="#lines"
    formNoValidate
    variant="secondary"
  >
    More lines
  </Button>
)
