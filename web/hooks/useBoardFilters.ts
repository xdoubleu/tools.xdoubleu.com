import { useEffect, useRef, useState } from 'react'
import { usePathname, useRouter, useSearchParams } from '@/hooks/navigation'
import { WAIT_KINDS } from '@/lib/factory/board'
import { WaitKind } from '@/lib/gen/factory/v1/factory_pb'

const REPO_PARAM = 'repo'
const LABEL_PARAM = 'label'
const QUERY_PARAM = 'q'
const SEARCH_DEBOUNCE_MS = 300
const WAIT_PARAM = 'wait'

/** The board's filters, kept in the URL so a refresh or a shared link keeps them. */
export function useBoardFilters() {
  const searchParams = useSearchParams()
  const router = useRouter()
  const pathname = usePathname()
  // The filter lives in the URL (?repo=<id>&label=a&label=b), so a refresh or a shared link keeps it.
  const [repoFilter, setRepoFilter] = useState(searchParams.get('repo') ?? '')
  const [labelFilter, setLabelFilter] = useState(searchParams.getAll(LABEL_PARAM))
  // The box shows what is typed; the board and the URL follow after a pause.
  const [search, setSearch] = useState(searchParams.get(QUERY_PARAM) ?? '')
  const [query, setQuery] = useState(search)
  const [waitFilter, setWaitFilter] = useState<WaitKind>(
    WAIT_KINDS.find((k) => k.slug === searchParams.get(WAIT_PARAM))?.kind ?? WaitKind.UNSPECIFIED
  )
  // Latest values for the debounced callback below.
  const latest = useRef({ searchParams })
  latest.current = { searchParams }

  useEffect(() => {
    const id = setTimeout(() => {
      const text = search.trim()
      setQuery(text)
      const next = new URLSearchParams(latest.current.searchParams)
      if (text === '') next.delete(QUERY_PARAM)
      else next.set(QUERY_PARAM, text)
      if (next.toString() !== latest.current.searchParams.toString()) {
        const url = next.toString()
        router.replace(url === '' ? pathname : `${pathname}?${url}`)
      }
    }, SEARCH_DEBOUNCE_MS)
    return () => clearTimeout(id)
  }, [search])

  const applyFilter = (repo: string, labels: string[]) => {
    setRepoFilter(repo)
    setLabelFilter(labels)
    const next = new URLSearchParams(searchParams)
    next.delete(REPO_PARAM)
    next.delete(LABEL_PARAM)
    if (repo !== '') next.set(REPO_PARAM, repo)
    labels.forEach((l) => next.append(LABEL_PARAM, l))
    const query = next.toString()
    router.replace(query === '' ? pathname : `${pathname}?${query}`)
  }

  const applyWaitFilter = (kind: WaitKind) => {
    setWaitFilter(kind)
    const next = new URLSearchParams(searchParams)
    next.delete(WAIT_PARAM)
    const slug = WAIT_KINDS.find((k) => k.kind === kind)?.slug
    if (slug) next.set(WAIT_PARAM, slug)
    const query = next.toString()
    router.replace(query === '' ? pathname : `${pathname}?${query}`)
  }

  return {
    repoFilter,
    labelFilter,
    search,
    setSearch,
    query,
    waitFilter,
    applyFilter,
    applyWaitFilter
  }
}
