import { create, isMessage, type DescMessage, type MessageInitShape } from '@bufbuild/protobuf'
import type { OfflineWrite } from '@/lib/offline/registry'
import { swrKeys } from '@/lib/swrKeys'
import {
  GetDropSuggestionsResponseSchema,
  GetFeedItemResponseSchema,
  GetFilterRuleSuggestionsResponseSchema,
  ItemSignalKind,
  ListCuratedFeedResponseSchema,
  ListFeedItemsResponseSchema,
  ListFeedsResponseSchema,
  ListFilterRulesResponseSchema
} from '@/lib/gen/feeds/v1/feeds_pb'
import {
  deleteFeedWrite,
  deleteFilterRuleWrite,
  dismissDropSuggestionWrite,
  dismissSuggestionWrite,
  feedWrites,
  recordItemSignalWrite,
  restoreFeedItemWrite,
  updateItemWrite
} from '@/lib/feeds/offlineWrites'

/** The cached response a write is applied to, and the hint it was queued with. */
type Cached = { key: unknown; data: unknown; hint?: unknown }

function run<I extends DescMessage>(
  write: OfflineWrite<I>,
  init: MessageInitShape<I>,
  { key, data, hint }: Cached
) {
  return write.apply(key, data, write.encode(init), hint)
}

const NOW = '2024-05-01T10:00:00.000Z'
const inbox = swrKeys.feedItems()

const items = () =>
  create(ListFeedItemsResponseSchema, {
    items: [
      { id: 'i1', feedId: 'f1', readProgressPct: 40 },
      { id: 'i2', feedId: 'f2', readAt: '2024-04-01T00:00:00Z', bookmarked: true }
    ],
    hasMore: true
  })

const listed = (data: unknown) => (isMessage(data, ListFeedItemsResponseSchema) ? data.items : [])

describe('feed offline writes', () => {
  it('leave unrelated keys and data untouched', () => {
    const data = items()
    for (const write of feedWrites) {
      expect(write.apply('/recipes', data, new Uint8Array(), undefined)).toBe(data)
      expect(write.apply(['/feeds/items'], data, new Uint8Array(), undefined)).toBe(data)
    }
    expect(
      run(updateItemWrite, { itemId: 'i1', read: true }, { key: inbox, data: 'nope', hint: NOW })
    ).toBe('nope')
  })

  it('marks an item read at the queued time, keeping an earlier read time', () => {
    const read = listed(
      run(updateItemWrite, { itemId: 'i1', read: true }, { key: inbox, data: items(), hint: NOW })
    )
    expect(read[0]).toMatchObject({ id: 'i1', readAt: NOW, readProgressPct: 40 })
    expect(read[1]).toMatchObject({ id: 'i2', readAt: '2024-04-01T00:00:00Z' })

    const again = listed(
      run(updateItemWrite, { itemId: 'i2', read: true }, { key: inbox, data: items(), hint: NOW })
    )
    expect(again[1].readAt).toBe('2024-04-01T00:00:00Z')

    const noHint = listed(
      run(updateItemWrite, { itemId: 'i1', read: true }, { key: inbox, data: items() })
    )
    expect(noHint[0].readAt).toBe('')
  })

  it('applies only the fields a write sets', () => {
    const unread = listed(
      run(
        updateItemWrite,
        { itemId: 'i2', read: false, bookmarked: false },
        { key: inbox, data: items(), hint: NOW }
      )
    )
    expect(unread[1]).toMatchObject({ readAt: '', bookmarked: false })
  })

  it('only raises read progress, capped at 100', () => {
    const pct = (value: number) =>
      listed(
        run(
          updateItemWrite,
          { itemId: 'i1', readProgressPct: value },
          { key: inbox, data: items(), hint: NOW }
        )
      )[0].readProgressPct
    expect(pct(70)).toBe(70)
    expect(pct(10)).toBe(40)
    expect(pct(150)).toBe(100)
  })

  it('patches the item list and the cached article body', () => {
    expect(
      listed(
        run(
          updateItemWrite,
          { itemId: 'i1', bookmarked: true },
          { key: swrKeys.feedItems(), data: items() }
        )
      )[0].bookmarked
    ).toBe(true)

    const body = create(GetFeedItemResponseSchema, { item: { id: 'i1', contentHtml: '<p>x</p>' } })
    expect(
      run(
        updateItemWrite,
        { itemId: 'i1', read: true },
        { key: swrKeys.feedItem('i1'), data: body, hint: NOW }
      )
    ).toMatchObject({ item: { contentHtml: '<p>x</p>', readAt: NOW } })
    expect(
      run(
        updateItemWrite,
        { itemId: 'i1', read: true },
        { key: swrKeys.feedItem('i2'), data: body }
      )
    ).toBe(body)
    const empty = create(GetFeedItemResponseSchema, {})
    expect(
      run(updateItemWrite, { itemId: 'i1' }, { key: swrKeys.feedItem('i1'), data: empty })
    ).toBe(empty)
  })

  it('removes a restored item from filtered and expired lists only', () => {
    const filtered = run(
      restoreFeedItemWrite,
      { itemId: 'i1' },
      { key: swrKeys.feedFilteredItems('f1'), data: items() }
    )
    expect(listed(filtered).map((i) => i.id)).toEqual(['i2'])

    const expired = run(
      restoreFeedItemWrite,
      { itemId: 'i1' },
      { key: swrKeys.feedExpiredItems('f1'), data: items() }
    )
    expect(listed(expired).map((i) => i.id)).toEqual(['i2'])

    const data = items()
    expect(run(restoreFeedItemWrite, { itemId: 'i1' }, { key: inbox, data })).toBe(data)
  })

  it('removes a deleted feed with its items, rules and suggestions', () => {
    const feeds = create(ListFeedsResponseSchema, { feeds: [{ id: 'f1' }, { id: 'f2' }] })
    expect(
      run(deleteFeedWrite, { feedId: 'f1' }, { key: swrKeys.feeds, data: feeds })
    ).toMatchObject({
      feeds: [{ id: 'f2' }]
    })
    expect(
      listed(run(deleteFeedWrite, { feedId: 'f1' }, { key: inbox, data: items() })).map((i) => i.id)
    ).toEqual(['i2'])

    const rules = create(ListFilterRulesResponseSchema, {
      rules: [
        { id: 'r1', feedId: 'f1' },
        { id: 'r2', feedId: '' }
      ]
    })
    expect(
      run(deleteFeedWrite, { feedId: 'f1' }, { key: swrKeys.feedFilterRules, data: rules })
    ).toMatchObject({
      rules: [{ id: 'r2' }]
    })

    const suggestions = create(GetFilterRuleSuggestionsResponseSchema, {
      suggestions: [
        { feedId: 'f1', category: 'News' },
        { feedId: 'f2', category: 'News' }
      ]
    })
    expect(
      run(
        deleteFeedWrite,
        { feedId: 'f1' },
        { key: swrKeys.feedFilterRuleSuggestions, data: suggestions }
      )
    ).toMatchObject({ suggestions: [{ feedId: 'f2' }] })

    expect(run(deleteFeedWrite, { feedId: 'f1' }, { key: swrKeys.feeds, data: rules })).toBe(rules)
    expect(
      run(deleteFeedWrite, { feedId: 'f1' }, { key: swrKeys.feedFilterRules, data: feeds })
    ).toBe(feeds)
    expect(
      run(
        deleteFeedWrite,
        { feedId: 'f1' },
        { key: swrKeys.feedFilterRuleSuggestions, data: feeds }
      )
    ).toBe(feeds)
  })

  it('removes a deleted rule and a dismissed suggestion', () => {
    const rules = create(ListFilterRulesResponseSchema, { rules: [{ id: 'r1' }, { id: 'r2' }] })
    expect(
      run(deleteFilterRuleWrite, { ruleId: 'r1' }, { key: swrKeys.feedFilterRules, data: rules })
    ).toMatchObject({ rules: [{ id: 'r2' }] })
    expect(run(deleteFilterRuleWrite, { ruleId: 'r1' }, { key: swrKeys.feeds, data: rules })).toBe(
      rules
    )

    const suggestions = create(GetFilterRuleSuggestionsResponseSchema, {
      suggestions: [
        { feedId: 'f1', category: 'News' },
        { feedId: 'f1', category: 'Sport' },
        { feedId: 'f2', category: 'News' }
      ]
    })
    const result = run(
      dismissSuggestionWrite,
      { feedId: 'f1', category: 'News' },
      { key: swrKeys.feedFilterRuleSuggestions, data: suggestions }
    )
    expect(result).toMatchObject({
      suggestions: [
        { feedId: 'f1', category: 'Sport' },
        { feedId: 'f2', category: 'News' }
      ]
    })
    expect(
      run(dismissSuggestionWrite, { feedId: 'f1' }, { key: swrKeys.feeds, data: suggestions })
    ).toBe(suggestions)
  })

  it('removes a dropped or dismissed feed from the drop suggestions', () => {
    const suggestions = create(GetDropSuggestionsResponseSchema, {
      suggestions: [{ feedId: 'f1' }, { feedId: 'f2' }]
    })
    expect(
      run(
        deleteFeedWrite,
        { feedId: 'f1' },
        { key: swrKeys.feedDropSuggestions, data: suggestions }
      )
    ).toMatchObject({ suggestions: [{ feedId: 'f2' }] })
    expect(
      run(
        dismissDropSuggestionWrite,
        { feedId: 'f2' },
        { key: swrKeys.feedDropSuggestions, data: suggestions }
      )
    ).toMatchObject({ suggestions: [{ feedId: 'f1' }] })
    expect(
      run(dismissDropSuggestionWrite, { feedId: 'f2' }, { key: swrKeys.feeds, data: suggestions })
    ).toBe(suggestions)
    expect(dismissDropSuggestionWrite.describe(dismissDropSuggestionWrite.encode({}))).toBe(
      'Dismiss a drop suggestion'
    )
  })

  it('describes each write', () => {
    expect(updateItemWrite.describe(updateItemWrite.encode({}))).toBe('Update an article')
    expect(restoreFeedItemWrite.describe(restoreFeedItemWrite.encode({}))).toBe(
      'Restore an article'
    )
    expect(deleteFeedWrite.describe(deleteFeedWrite.encode({}))).toBe('Remove a feed')
    expect(deleteFilterRuleWrite.describe(deleteFilterRuleWrite.encode({}))).toBe(
      'Delete a filter rule'
    )
    expect(
      dismissSuggestionWrite.describe(dismissSuggestionWrite.encode({ category: 'News' }))
    ).toBe('Dismiss the “News” suggestion')
  })

  it('refetches feeds, skipping the refetch after a sent item update', () => {
    expect(feedWrites).toEqual([
      updateItemWrite,
      recordItemSignalWrite,
      restoreFeedItemWrite,
      deleteFeedWrite,
      deleteFilterRuleWrite,
      dismissSuggestionWrite,
      dismissDropSuggestionWrite
    ])
    for (const write of feedWrites) {
      expect(write.revalidate).toBe(write === recordItemSignalWrite ? '/feeds/curated' : '/feeds')
      expect(write.revalidateOnSuccess).toBe(
        write !== updateItemWrite && write !== recordItemSignalWrite
      )
    }
  })

  describe('curated stream', () => {
    const curated = () =>
      create(ListCuratedFeedResponseSchema, {
        items: [{ item: { id: 'c1' } }, { item: { id: 'c2' } }]
      })
    const ids = (data: unknown) =>
      isMessage(data, ListCuratedFeedResponseSchema) ? data.items.map((e) => e.item?.id) : []

    it('patches a bookmark onto the curated card', () => {
      const out = run(
        updateItemWrite,
        { itemId: 'c1', bookmarked: true },
        { key: swrKeys.feedCurated, data: curated(), hint: NOW }
      )
      expect(isMessage(out, ListCuratedFeedResponseSchema) && out.items[0].item?.bookmarked).toBe(
        true
      )
    })

    it('drops a dismissed card, but keeps one that was only opened', () => {
      const dismissed = run(
        recordItemSignalWrite,
        { itemId: 'c1', kind: ItemSignalKind.DISMISSED },
        { key: swrKeys.feedCurated, data: curated() }
      )
      expect(ids(dismissed)).toEqual(['c2'])
      const opened = run(
        recordItemSignalWrite,
        { itemId: 'c1', kind: ItemSignalKind.OPENED },
        { key: swrKeys.feedCurated, data: curated() }
      )
      expect(ids(opened)).toEqual(['c1', 'c2'])
    })

    it('drops entries without an item and leaves other keys alone', () => {
      const data = create(ListCuratedFeedResponseSchema, {
        items: [{ item: { id: 'c1' } }, {}]
      })
      const out = run(
        updateItemWrite,
        { itemId: 'c1', read: true },
        { key: swrKeys.feedCurated, data, hint: NOW }
      )
      expect(ids(out)).toEqual(['c1'])
      const other = run(
        recordItemSignalWrite,
        { itemId: 'c1', kind: ItemSignalKind.DISMISSED },
        { key: '/other', data: curated() }
      )
      expect(ids(other)).toEqual(['c1', 'c2'])
    })
  })
})
