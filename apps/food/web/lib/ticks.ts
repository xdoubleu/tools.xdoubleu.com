// What is ticked off the shopping list, on this phone only. web/public/food-list.js
// writes the same cookie.
const COOKIE = 'food_ticks'
const YEAR = 365 * 24 * 60 * 60

/** The short name of an item in the cookie, which can't hold many long ones. */
export const tickKey = (id: string) => id.slice(0, 8)

export function readTicks(request: Request): string[] {
  const cookie = request.headers.get('Cookie') ?? ''
  const found = new RegExp(`(?:^|;\\s*)${COOKIE}=([\\w.-]+)`).exec(cookie)
  return found ? found[1].split('.') : []
}

export const ticksCookie = (keys: string[]) =>
  `${COOKIE}=${keys.join('.')}; Path=/; Max-Age=${YEAR}; SameSite=Lax`
