# components/ui/

<!--
GENERATED FILE — do not edit by hand.
Run `npm run generate:ui-catalog` from web/ after changing components/ui/.
Source: web/components/ui/*.tsx (JSDoc + exported prop types).
-->

Every shared UI primitive. **Check here before building a component**; if
nothing fits, add a primitive here — ESLint blocks styling raw elements at call
sites ([`docs/convention-ui-standards.md`](../../../docs/convention-ui-standards.md)).

"Also accepts" props are forwarded to the underlying element.

## Primitives

### `CardLinkStatus.tsx`

#### `CardLinkStatus`

Spinner inside a card's (relative) `<Link>` while its navigation is pending.

### `LoadMoreButton.tsx`

#### `LoadMoreButton`

### `PageLoading.tsx`

#### `PageLoading`

### `alert.tsx`

#### `Alert`

Inline message banner. `danger` announces immediately (`role="alert"`); the other tones are polite (`role="status"`).

| Prop   | Type                                        | Required | Notes |
| ------ | ------------------------------------------- | -------- | ----- |
| `tone` | `'danger' \| 'success' \| 'warn' \| 'info'` |          |       |

Also accepts: `HTMLAttributes<HTMLDivElement>`

### `artwork.tsx`

#### `Artwork`

A cover, poster or artwork thumbnail that keeps its box, with a muted-initials fallback.

| Prop          | Type                 | Required | Notes                                                                    |
| ------------- | -------------------- | -------- | ------------------------------------------------------------------------ |
| `src`         | `string`             | yes      | Hotlinked image; the fallback shows when empty or when it fails to load. |
| `title`       | `string`             | yes      | What the artwork shows; the fallback is its initials.                    |
| `fallbackSrc` | `string`             |          | Tried once when `src` fails to load, before the initials.                |
| `size`        | `keyof typeof SIZES` | yes      | sm/md/lg are 2:3 covers and posters; square is 64px; wide is 16:9.       |
| `initials`    | `1 \| 2`             |          | Words the fallback takes an initial from.                                |
| `alt`         | `string`             |          | Empty by default: a caption beside the artwork usually names it.         |
| `className`   | `string`             |          |                                                                          |

### `badge.tsx`

#### `Badge`

Small inline status pill. Pick the variant by meaning, not colour.

| Prop      | Type                                                          | Required | Notes |
| --------- | ------------------------------------------------------------- | -------- | ----- |
| `variant` | `'default' \| 'secondary' \| 'success' \| 'warn' \| 'danger'` |          |       |

Also accepts: `HTMLAttributes<HTMLSpanElement>`

### `breadcrumb.tsx`

#### `Breadcrumb`

Navigation trail; the last item is the current page. Use instead of one-off "back" links.

### `button.tsx`

#### `Button`

| Prop      | Type                                                             | Required | Notes                                                                               |
| --------- | ---------------------------------------------------------------- | -------- | ----------------------------------------------------------------------------------- |
| `variant` | `'default' \| 'secondary' \| 'ghost' \| 'destructive' \| 'link'` |          |                                                                                     |
| `size`    | `'sm' \| 'md' \| 'lg' \| 'icon' \| 'iconSm'`                     |          |                                                                                     |
| `asChild` | `boolean`                                                        |          | Render the child element as the button (e.g. a `<Link>`), inheriting button styles. |

Also accepts: `ButtonHTMLAttributes<HTMLButtonElement>`

### `card.tsx`

#### `Card`

Static surface for grouped content. Use `LinkCard` when the card navigates, `interactiveCardClass` for other clickable cards.

| Prop      | Type                        | Required | Notes                                                                                                                                                  |
| --------- | --------------------------- | -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `variant` | `keyof typeof cardVariants` |          | `inset` is a flat panel nested inside a card or dialog (list rows, notes).                                                                             |
| `padding` | `keyof typeof cardPadding`  |          | Inner padding; `md` by default, `sm` for `inset`. Use `none` when the card holds `CardHeader`/`CardContent` or edge-to-edge rows, never a `p-*` class. |

Also accepts: `HTMLAttributes<HTMLDivElement>`

#### `CardContent`

Main body of a `Card`, padded to line up with `CardHeader`.

#### `CardDescription`

Muted supporting line inside a `CardHeader`.

#### `CardFooter`

Action row at the bottom of a `Card`.

#### `CardHeader`

Title/description block at the top of a `Card`.

#### `CardTitle`

Heading inside a `CardHeader`.

#### `interactiveCardClass`

Hover/focus treatment for clickable cards. The accent ring shows at rest so cards read as interactive on touch; it intensifies on hover/active.

### `checkbox.tsx`

#### `Checkbox`

Styled native checkbox; pass `label` to get the wrapping `<label>` (a bare one is a 16px target).

| Prop             | Type        | Required | Notes                                                                                   |
| ---------------- | ----------- | -------- | --------------------------------------------------------------------------------------- |
| `label`          | `ReactNode` |          | Rendered in a 44px-tall wrapping `<label>`; wrap text in `sr-only` to hide it visually. |
| `labelClassName` | `string`    |          |                                                                                         |

Also accepts: `Omit<InputHTMLAttributes<HTMLInputElement>, 'type'>`

### `collapsible.tsx`

#### `Collapsible`

Disclosure section with a chevron trigger and its own open state.

| Prop               | Type        | Required | Notes                                                  |
| ------------------ | ----------- | -------- | ------------------------------------------------------ |
| `title`            | `ReactNode` | yes      |                                                        |
| `defaultCollapsed` | `boolean`   |          |                                                        |
| `children`         | `ReactNode` | yes      |                                                        |
| `className`        | `string`    |          |                                                        |
| `triggerClassName` | `string`    |          | Applied to the trigger, e.g. to change its type scale. |

### `collection-grid.tsx`

#### `CollectionGrid`

The responsive grid of a collection's `ItemCard`s: one column on phones, two, then three.

### `collection-toolbar.tsx`

#### `CollectionToolbar`

Search, facet chips and the result count above a collection. The search filters the list; adding from a catalogue is a separate control with its own label.

| Prop            | Type                      | Required | Notes                                                                            |
| --------------- | ------------------------- | -------- | -------------------------------------------------------------------------------- |
| `noun`          | `string`                  | yes      | What the search looks through, e.g. "recipes": names the field "Search recipes". |
| `query`         | `string`                  | yes      |                                                                                  |
| `onQueryChange` | `(query: string) => void` | yes      |                                                                                  |
| `facets`        | `CollectionFacet[]`       |          |                                                                                  |
| `children`      | `ReactNode`               |          | Extra controls (selects, a sort) after the facets.                               |
| `count`         | `number`                  | yes      | Items shown after search and filters.                                            |

### `combobox.tsx`

#### `Combobox`

| Prop                | Type                                    | Required | Notes                                                                                                |
| ------------------- | --------------------------------------- | -------- | ---------------------------------------------------------------------------------------------------- |
| `value`             | `string`                                | yes      |                                                                                                      |
| `onChange`          | `(value: string) => void`               | yes      |                                                                                                      |
| `onSelect`          | `(value: string) => void`               |          | Called when the user picks a suggestion (click, keyboard, or blur snap).                             |
| `suggestions`       | `string[]`                              | yes      |                                                                                                      |
| `placeholder`       | `string`                                |          |                                                                                                      |
| `className`         | `string`                                |          |                                                                                                      |
| `id`                | `string`                                |          | The input's `id`, for a `Field` label.                                                               |
| `autoFocus`         | `boolean`                               |          |                                                                                                      |
| `onEnter`           | `() => void`                            |          | Called when Enter is pressed and no suggestion is highlighted.                                       |
| `'aria-label'`      | `string`                                |          |                                                                                                      |
| `filterSuggestions` | `boolean`                               |          | `false` shows `suggestions` as given, for results already filtered elsewhere (e.g. a server search). |
| `listInFlow`        | `boolean`                               |          | Renders the list in the flow instead of floating, so it isn't clipped inside a scrolling sheet.      |
| `inputProps`        | `InputHTMLAttributes<HTMLInputElement>` |          | Passed to the field's own input, e.g. `required` or autocomplete hints.                              |

### `connection-row.tsx`

#### `ConnectionRow`

One third-party integration with its connection status and controls.

| Prop        | Type        | Required | Notes                                                                    |
| ----------- | ----------- | -------- | ------------------------------------------------------------------------ |
| `name`      | `ReactNode` | yes      | Provider name, e.g. "Todoist".                                           |
| `connected` | `boolean`   | yes      |                                                                          |
| `detail`    | `ReactNode` |          | Muted line under the name, e.g. when it was connected.                   |
| `actions`   | `ReactNode` |          | Connect/disconnect controls; they wrap under the name on narrow screens. |
| `className` | `string`    |          |                                                                          |

### `date-input.tsx`

#### `DateInput`

Native date input on every viewport; its value is always 'YYYY-MM-DD' or ''.

| Prop           | Type                      | Required | Notes              |
| -------------- | ------------------------- | -------- | ------------------ |
| `value`        | `string`                  | yes      | 'YYYY-MM-DD' or '' |
| `onChange`     | `(value: string) => void` | yes      |                    |
| `onBlur`       | `() => void`              |          |                    |
| `id`           | `string`                  |          |                    |
| `className`    | `string`                  |          |                    |
| `'aria-label'` | `string`                  |          |                    |

### `date-range-fields.tsx`

#### `DateRangeFields`

Labelled From/To date pair: stacked on phones, side by side from `sm`.

| Prop            | Type                      | Required | Notes                                                                           |
| --------------- | ------------------------- | -------- | ------------------------------------------------------------------------------- |
| `idPrefix`      | `string`                  | yes      | Prefix for the two input ids (`<prefix>-from`, `<prefix>-to`); unique per page. |
| `start`         | `string`                  | yes      |                                                                                 |
| `onStartChange` | `(value: string) => void` | yes      |                                                                                 |
| `end`           | `string`                  | yes      |                                                                                 |
| `onEndChange`   | `(value: string) => void` | yes      |                                                                                 |
| `className`     | `string`                  |          |                                                                                 |

### `detail-header.tsx`

#### `DetailHeader`

The top of an item's page: breadcrumb, artwork, title, facts, one status control and the actions. Every item page (book, game, movie, recipe, learning path) uses it so artwork, status and delete sit in the same place.

| Prop         | Type                     | Required | Notes                                                                            |
| ------------ | ------------------------ | -------- | -------------------------------------------------------------------------------- |
| `breadcrumb` | `BreadcrumbItem[]`       | yes      |                                                                                  |
| `title`      | `string`                 | yes      |                                                                                  |
| `subtitle`   | `string`                 |          | Muted line under the title, e.g. an original title.                              |
| `artwork`    | `ReactNode`              |          | An `Artwork`; beside the title from `sm`, above it on phones.                    |
| `meta`       | `ReactNode`              |          | One muted line of facts.                                                         |
| `status`     | `ReactNode`              |          | The item's one status control (`SegmentedTabs`, or a `Select` past five values). |
| `favourite`  | `ReactNode`              |          | Favourite toggle, next to the title.                                             |
| `actions`    | `ReactNode`              |          | Bordered header actions such as Edit.                                            |
| `menu`       | `DetailHeaderMenuItem[]` |          | Overflow menu for delete and remove.                                             |
| `className`  | `string`                 |          |                                                                                  |

### `dialog.tsx`

#### `ConfirmDialog`

Confirmation prompt for an irreversible action. Prefer this over composing `Dialog` by hand so every confirm step reads and behaves the same.

| Prop              | Type                      | Required | Notes                                                                            |
| ----------------- | ------------------------- | -------- | -------------------------------------------------------------------------------- |
| `open`            | `boolean`                 | yes      |                                                                                  |
| `onOpenChange`    | `(open: boolean) => void` | yes      |                                                                                  |
| `title`           | `ReactNode`               | yes      |                                                                                  |
| `description`     | `ReactNode`               |          | Say what will happen, especially what cannot be undone.                          |
| `confirmLabel`    | `string`                  |          |                                                                                  |
| `pendingLabel`    | `string`                  |          | Shown on the confirm button while `pending` — a `…`-suffixed present participle. |
| `cancelLabel`     | `string`                  |          |                                                                                  |
| `destructive`     | `boolean`                 |          | Styles the confirm action as destructive.                                        |
| `pending`         | `boolean`                 |          |                                                                                  |
| `confirmDisabled` | `boolean`                 |          | Blocks confirming while required input in `children` is missing.                 |
| `onConfirm`       | `() => void`              | yes      |                                                                                  |
| `children`        | `ReactNode`               |          |                                                                                  |

#### `Dialog`

| Prop           | Type                      | Required | Notes |
| -------------- | ------------------------- | -------- | ----- |
| `open`         | `boolean`                 | yes      |       |
| `onOpenChange` | `(open: boolean) => void` | yes      |       |
| `modal`        | `boolean`                 |          |       |
| `children`     | `ReactNode`               | yes      |       |

#### `DialogClose`

44px close control; defaults to a `×` glyph labelled "Close".

#### `DialogContent`

| Prop        | Type                                             | Required | Notes                                                                                        |
| ----------- | ------------------------------------------------ | -------- | -------------------------------------------------------------------------------------------- |
| `children`  | `ReactNode`                                      | yes      |                                                                                              |
| `className` | `string`                                         |          |                                                                                              |
| `side`      | `'center' \| 'right' \| 'fullscreen' \| 'sheet'` |          | `sheet` (default) docks to the bottom on phones and centers from `sm` up; `center` opts out. |

#### `DialogDescription`

#### `DialogFooter`

Right-aligned action row, pinned to the bottom of a scrolling dialog so its actions stay reachable. Put the confirming action last.

#### `DialogHeader`

#### `DialogTitle`

### `field-error.tsx`

#### `FieldError`

Small announced error line under a form control. Use `Alert tone="danger"` for a form-level error.

| Prop        | Type        | Required | Notes                                                                  |
| ----------- | ----------- | -------- | ---------------------------------------------------------------------- |
| `id`        | `string`    |          | Point the control's `aria-describedby` at this.                        |
| `children`  | `ReactNode` |          | Nothing renders while empty, so it can sit beside a field permanently. |
| `className` | `string`    |          |                                                                        |

### `field.tsx`

#### `Field`

A form control with its label and hint/error, stacked.

| Prop        | Type        | Required | Notes                                                                                               |
| ----------- | ----------- | -------- | --------------------------------------------------------------------------------------------------- |
| `label`     | `ReactNode` | yes      |                                                                                                     |
| `htmlFor`   | `string`    | yes      | The control's `id`, so tapping the label focuses it.                                                |
| `hint`      | `ReactNode` |          | Muted help text under the control.                                                                  |
| `error`     | `ReactNode` |          | Validation message; replaces `hint` while set. Its id is `{htmlFor}-error`, for `aria-describedby`. |
| `children`  | `ReactNode` | yes      |                                                                                                     |
| `className` | `string`    |          |                                                                                                     |

### `grouped-list.tsx`

#### `GroupedList`

A list of single-line items on one rounded surface with hairline dividers, instead of a stack of bordered cards. Rows are `GroupedListItem`s; give the list an `aria-label`.

#### `GroupedListItem`

One row of a `GroupedList`, at least a tap target tall.

### `input.tsx`

#### `Input`

### `item-card.tsx`

#### `ItemCard`

One entry of a collection: artwork, title, one meta line and an optional status.

| Prop           | Type        | Required | Notes                                                                                    |
| -------------- | ----------- | -------- | ---------------------------------------------------------------------------------------- |
| `href`         | `string`    |          | Where the card navigates; without it the card is static.                                 |
| `title`        | `string`    | yes      |                                                                                          |
| `artwork`      | `ReactNode` |          | An `Artwork` or icon, left of the text.                                                  |
| `meta`         | `ReactNode` |          | One muted line under the title.                                                          |
| `status`       | `ReactNode` |          | A `Badge` or similar, under the meta line.                                               |
| `actions`      | `ReactNode` |          | Controls in a footer that never navigates.                                               |
| `details`      | `ReactNode` |          | A full-width, stacked region in the footer for richer controls (e.g. ratings, progress). |
| `'aria-label'` | `string`    |          | Accessible name for the link when the body has more than the title.                      |

### `label.tsx`

#### `Label`

### `link-card.tsx`

#### `LinkCard`

A card that navigates, with its controls kept out of the link area.

| Prop            | Type        | Required | Notes                                                                                   |
| --------------- | ----------- | -------- | --------------------------------------------------------------------------------------- |
| `href`          | `string`    | yes      |                                                                                         |
| `children`      | `ReactNode` | yes      | The navigating zone: cover, title, meta. Keep controls out of it.                       |
| `actions`       | `ReactNode` |          | Controls in a separate footer that never navigates, so a near-miss can't open the page. |
| `'aria-label'`  | `string`    |          | Accessible name for the link when `children` has no clear text.                         |
| `external`      | `boolean`   |          | Full page load, for a same-origin path another service serves (e.g. `/grafana`).        |
| `className`     | `string`    |          |                                                                                         |
| `linkClassName` | `string`    |          |                                                                                         |

### `link.tsx`

#### `Link`

In-app links navigate client-side; absolute URLs render a plain anchor.

#### `useLinkPending`

True inside a `<Link>` while the navigation it started is still loading.

### `menu-item.tsx`

#### `MenuItem`

### `page-container.tsx`

#### `PageContainer`

Every size but `centered` starts at the shell's left edge, so titles line up across pages.

| Prop   | Type                 | Required | Notes |
| ------ | -------------------- | -------- | ----- |
| `size` | `keyof typeof sizes` |          |       |

Also accepts: `HTMLAttributes<HTMLDivElement>`

### `page-header.tsx`

#### `PageHeader`

The page's `<h1>` row. Every page uses this instead of a hand-styled heading.

| Prop          | Type               | Required | Notes                                                             |
| ------------- | ------------------ | -------- | ----------------------------------------------------------------- |
| `title`       | `ReactNode`        | yes      |                                                                   |
| `breadcrumb`  | `BreadcrumbItem[]` |          | Trail above the title; the last item is the current page.         |
| `description` | `ReactNode`        |          | Muted line under the title.                                       |
| `actions`     | `ReactNode`        |          | Page-level controls; they wrap under the title on narrow screens. |
| `className`   | `string`           |          |                                                                   |

#### `PageHeaderLink`

Navigation to another page in `PageHeader` `actions`, bordered like the `secondary` command buttons beside it.

| Prop       | Type        | Required | Notes                                |
| ---------- | ----------- | -------- | ------------------------------------ |
| `href`     | `string`    | yes      |                                      |
| `children` | `ReactNode` | yes      |                                      |
| `icon`     | `ReactNode` |          | Leading icon; mark it `aria-hidden`. |

#### `PageHeaderSettingsLink`

`PageHeaderLink` to an app's settings page, with the gear icon.

### `popover.tsx`

#### `Popover`

Trigger plus a portalled fixed panel (never clipped by overflow ancestors) that closes on outside click and Escape, flips upward when space below is short, and caps its height to the viewport. Opening moves focus into the panel (its first `menuitem` for a menu, which arrow keys then move between); closing, or tabbing out, returns focus to the trigger.

| Prop           | Type                                                           | Required | Notes                                                                        |
| -------------- | -------------------------------------------------------------- | -------- | ---------------------------------------------------------------------------- |
| `trigger`      | `(props: { open: boolean; onClick: () => void }) => ReactNode` | yes      |                                                                              |
| `children`     | `ReactNode`                                                    | yes      |                                                                              |
| `className`    | `string`                                                       |          |                                                                              |
| `align`        | `'left' \| 'right'`                                            |          | Alignment of the panel relative to the trigger. Defaults to "right".         |
| `open`         | `boolean`                                                      |          | Controls the open state, e.g. to close the panel after a menu action.        |
| `onOpenChange` | `(open: boolean) => void`                                      |          |                                                                              |
| `'aria-label'` | `string`                                                       |          | Names the panel for screen readers; without it the trigger labels the panel. |

#### `PopoverTrigger`

A plain button styled for use as a popover trigger.

### `progress-bar.tsx`

#### `ProgressBar`

Thin horizontal `role="progressbar"` track; `value` is clamped to `0…max`.

| Prop           | Type                                          | Required | Notes                                                               |
| -------------- | --------------------------------------------- | -------- | ------------------------------------------------------------------- |
| `value`        | `number`                                      | yes      |                                                                     |
| `max`          | `number`                                      |          | Defaults to 100, so `value` reads as a percentage.                  |
| `'aria-label'` | `string`                                      | yes      | Names the bar for screen readers, e.g. "Reading progress".          |
| `valueText`    | `string`                                      |          | Text read out instead of the bare number, e.g. "12 of 30 chapters". |
| `tone`         | `'accent' \| 'success' \| 'warn' \| 'danger'` |          | Fill colour token; defaults to the accent.                          |
| `className`    | `string`                                      |          |                                                                     |

### `radio-group.tsx`

#### `Radio`

A bare styled radio for call sites that supply their own label and layout.

#### `RadioGroup`

| Prop       | Type                      | Required | Notes |
| ---------- | ------------------------- | -------- | ----- |
| `name`     | `string`                  | yes      |       |
| `value`    | `string`                  | yes      |       |
| `onChange` | `(value: string) => void` | yes      |       |

Also accepts: `Omit<HTMLAttributes<HTMLDivElement>, 'onChange'>`

#### `RadioGroupItem`

One labelled radio inside a `RadioGroup`. Use `Radio` for a custom layout.

| Prop    | Type     | Required | Notes |
| ------- | -------- | -------- | ----- |
| `value` | `string` | yes      |       |
| `label` | `string` | yes      |       |

Also accepts: `Omit<
InputHTMLAttributes<HTMLInputElement>,
'type' | 'name' | 'checked' | 'onChange'

> `

### `rating-stars.tsx`

#### `RatingStars`

Five-star rating; an image when read-only, star buttons otherwise.

| Prop       | Type                      | Required | Notes                                                                                                      |
| ---------- | ------------------------- | -------- | ---------------------------------------------------------------------------------------------------------- |
| `value`    | `number`                  | yes      | 1–5 stars; 0 is unrated.                                                                                   |
| `onChange` | `(value: number) => void` |          | Omit for a read-only display. Clicking the current rating passes 0 (clear).                                |
| `disabled` | `boolean`                 |          |                                                                                                            |
| `size`     | `'sm' \| 'md'`            |          | Glyph size: "sm" (default) for cards, "md" for detail pages. Interactive stars are 44px targets on phones. |

### `remove-button.tsx`

#### `RemoveButton`

Icon-only × that removes a row, chip or attachment; turns danger on hover and focus.

| Prop           | Type     | Required | Notes                                 |
| -------------- | -------- | -------- | ------------------------------------- |
| `'aria-label'` | `string` | yes      | Names what goes, e.g. "Remove Flour". |

Also accepts: `Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'>`

### `section-card.tsx`

#### `SectionCard`

A `Card` with the standard title/description/action header; don't hand-assemble one.

| Prop               | Type        | Required | Notes                                                                          |
| ------------------ | ----------- | -------- | ------------------------------------------------------------------------------ |
| `title`            | `ReactNode` | yes      |                                                                                |
| `description`      | `ReactNode` |          | Muted line under the title.                                                    |
| `action`           | `ReactNode` |          | Right-aligned controls on the title row (a refresh button, a filter, a count). |
| `children`         | `ReactNode` | yes      |                                                                                |
| `className`        | `string`    |          |                                                                                |
| `contentClassName` | `string`    |          | Applied to the body wrapper, not the card.                                     |

### `section-heading.tsx`

#### `SectionHeading`

Heading for a section of a page. Use it instead of a hand-styled `<h2>`/`<h3>`.

| Prop        | Type                     | Required | Notes                                                                                   |
| ----------- | ------------------------ | -------- | --------------------------------------------------------------------------------------- |
| `children`  | `ReactNode`              | yes      |                                                                                         |
| `level`     | `'section' \| 'eyebrow'` |          | `section` is the serif heading under `PageHeader`; `eyebrow` the small uppercase label. |
| `as`        | `'h2' \| 'h3' \| 'h4'`   |          | Heading element; defaults to `h2` for `section`, `h3` for `eyebrow`.                    |
| `actions`   | `ReactNode`              |          | Right-aligned controls on the heading row; they wrap under it on narrow screens.        |
| `id`        | `string`                 |          |                                                                                         |
| `className` | `string`                 |          |                                                                                         |

### `segmented-tabs.tsx`

#### `SegmentedTabs`

The one way to switch between a few views, sibling sections or a scope (Mine/Family): a single track whose selected segment slides to the tapped option. Segments share the track equally. Filters are `TogglePill`s and actions are `Button`s, never this.

| Prop           | Type                       | Required | Notes                                           |
| -------------- | -------------------------- | -------- | ----------------------------------------------- |
| `value`        | `T \| null`                | yes      | `null` when no option is selected.              |
| `onChange`     | `(value: T) => void`       | yes      |                                                 |
| `options`      | `SegmentedTabsOption<T>[]` | yes      |                                                 |
| `'aria-label'` | `string`                   | yes      | Names the tablist for screen readers.           |
| `disabled`     | `boolean`                  |          | Locks every segment, e.g. while a change saves. |
| `className`    | `string`                   |          |                                                 |

### `select.tsx`

#### `Select`

### `settings-section.tsx`

#### `SettingsSection`

One group on a settings page. Stack them in `SettingsSections`, which owns the spacing between groups; don't add dividers.

| Prop          | Type        | Required | Notes                       |
| ------------- | ----------- | -------- | --------------------------- |
| `title`       | `ReactNode` | yes      |                             |
| `description` | `ReactNode` |          | Muted line under the title. |
| `actions`     | `ReactNode` |          | Controls on the title row.  |
| `children`    | `ReactNode` | yes      |                             |
| `className`   | `string`    |          |                             |

#### `SettingsSections`

Vertical stack of `SettingsSection`s with the standard gap between them.

### `shelf-sidebar.tsx`

#### `ShelfSidebar`

| Prop              | Type                    | Required | Notes                                                               |
| ----------------- | ----------------------- | -------- | ------------------------------------------------------------------- |
| `shelves`         | `SidebarShelf[]`        | yes      |                                                                     |
| `allTags`         | `SidebarTag[]`          |          |                                                                     |
| `selectedShelfId` | `string \| null`        | yes      |                                                                     |
| `selectedTag`     | `string \| null`        | yes      |                                                                     |
| `onSelectShelf`   | `(id: string) => void`  | yes      |                                                                     |
| `onSelectTag`     | `(tag: string) => void` | yes      |                                                                     |
| `onManage`        | `() => void`            |          | Omit on read-only views (public profile) to hide shelf/tag editing. |
| `series`          | `SidebarSeries[]`       |          | Links to each series page; omit where those pages aren't reachable. |

### `skeleton.tsx`

#### `Skeleton`

Placeholder block that reserves a loading region's final size so content doesn't shift in.

### `stat.tsx`

#### `ChartCard`

A titled card holding one chart: the second step of the stats layout (tiles, charts, lists).

| Prop       | Type           | Required | Notes                                                                  |
| ---------- | -------------- | -------- | ---------------------------------------------------------------------- |
| `title`    | `string`       | yes      |                                                                        |
| `children` | `ReactElement` | yes      | One recharts chart; sized to the card. Style it from `lib/chartTheme`. |
| `empty`    | `string`       |          | Shown instead of the chart when there is nothing to plot.              |
| `note`     | `ReactNode`    |          | Muted footnote under the chart, e.g. what is left out.                 |

#### `RankedList`

A titled card of label/value rows: the last step of the stats layout.

| Prop    | Type           | Required | Notes                        |
| ------- | -------------- | -------- | ---------------------------- |
| `title` | `string`       | yes      |                              |
| `items` | `RankedItem[]` | yes      |                              |
| `empty` | `string`       | yes      | Shown when `items` is empty. |
| `note`  | `ReactNode`    |          |                              |

#### `StatTile`

One labelled number in a stats row; structured content belongs in a `SectionCard`.

| Prop        | Type                                           | Required | Notes                                                                    |
| ----------- | ---------------------------------------------- | -------- | ------------------------------------------------------------------------ |
| `label`     | `string`                                       | yes      |                                                                          |
| `value`     | `ReactNode`                                    | yes      |                                                                          |
| `tone`      | `'default' \| 'success' \| 'warn' \| 'danger'` |          | Colours the value only — the label stays muted so tiles scan as one row. |
| `hint`      | `ReactNode`                                    |          | Optional muted line under the value (a delta, a unit, a timestamp).      |
| `href`      | `string`                                       |          | Renders the tile as a navigable card with a pending-navigation spinner.  |
| `className` | `string`                                       |          |                                                                          |

#### `StatTileGrid`

Responsive grid for a row of `StatTile`s: two up on mobile, `columns` from `sm`.

### `states.tsx`

#### `EmptyState`

Message for a list or section with nothing in it yet. Centred (`page`) by default; `inline` for an empty list inside a field, dialog section or panel.

| Prop       | Type         | Required | Notes                                                                      |
| ---------- | ------------ | -------- | -------------------------------------------------------------------------- |
| `children` | `ReactNode`  | yes      |                                                                            |
| `icon`     | `LucideIcon` |          | Muted icon above the message; the empty state of a collection carries one. |
| `action`   | `ReactNode`  |          | Optional call to action under the message, e.g. a "New recipe" button.     |

Also accepts: `StateProps`

#### `ErrorState`

Fetch failure message: "Failed to load {what}."

#### `LoadingState`

Loading placeholder; `label` names what is loading ("recipe" → "Loading recipe…").

### `tab-bar.tsx`

#### `TabBar`

The global phone bar: equal slots, each an icon over a short label, fixed to the bottom edge above the home indicator. Hidden from `lg`, where the sidebar takes over. The shell reserves `--tab-bar-height` below the page so nothing sits underneath it.

| Prop           | Type           | Required | Notes                                  |
| -------------- | -------------- | -------- | -------------------------------------- |
| `items`        | `TabBarItem[]` | yes      |                                        |
| `'aria-label'` | `string`       | yes      | Names the landmark for screen readers. |
| `className`    | `string`       |          |                                        |

### `table.tsx`

#### `SortableHeader`

| Prop     | Type                      | Required | Notes |
| -------- | ------------------------- | -------- | ----- |
| `dir`    | `'asc' \| 'desc' \| null` | yes      |       |
| `onSort` | `() => void`              | yes      |       |

Also accepts: `Omit<ThHTMLAttributes<HTMLTableCellElement>, 'dir'>`

#### `Table`

#### `TableBody`

#### `TableCell`

#### `TableHead`

#### `TableHeader`

#### `TableRow`

### `textarea.tsx`

#### `Textarea`

### `toggle-icon-button.tsx`

#### `ToggleIconButton`

On/off glyph button; `aria-pressed` makes it announce as a toggle.

| Prop          | Type                                             | Required | Notes                                                          |
| ------------- | ------------------------------------------------ | -------- | -------------------------------------------------------------- |
| `active`      | `boolean`                                        | yes      | Current state — drives `aria-pressed` and the amber treatment. |
| `onToggle`    | `(event: MouseEvent<HTMLButtonElement>) => void` | yes      |                                                                |
| `label`       | `string`                                         | yes      | `aria-label` while off, e.g. "Add to favourites".              |
| `activeLabel` | `string`                                         | yes      | `aria-label` while on, e.g. "Remove from favourites".          |
| `children`    | `ReactNode`                                      | yes      |                                                                |
| `className`   | `string`                                         |          |                                                                |

#### `toggleGlyphClass`

Amber-when-on treatment shared by every glyph toggle.

### `toggle-pill.tsx`

#### `TogglePill`

Filter chip for selectable attributes: a light outline when off, a tinted accent fill with a check when on (unlike a read-only `Badge`, and visibly lighter than a `Button`). Sets `aria-pressed`. Switching views is `SegmentedTabs`, not a row of these.

| Prop        | Type        | Required | Notes                                                                                 |
| ----------- | ----------- | -------- | ------------------------------------------------------------------------------------- |
| `label`     | `ReactNode` | yes      | Pill contents. A plain string in the common case; a fragment when it carries a count. |
| `active`    | `boolean`   | yes      |                                                                                       |
| `className` | `string`    |          |                                                                                       |

Also accepts: `Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'children'>`

### `toolbar.tsx`

#### `Toolbar`

The search-and-filter row between `PageHeader` and a list; every list page uses this one.

| Prop           | Type        | Required | Notes                                                                                  |
| -------------- | ----------- | -------- | -------------------------------------------------------------------------------------- |
| `search`       | `ReactNode` |          | Leading search field; it takes the remaining width and wraps to its own row on phones. |
| `children`     | `ReactNode` |          | Filter controls (`Select`, `TogglePill`s, `SegmentedTabs`) after the search.           |
| `trailing`     | `ReactNode` |          | Right-aligned trailing slot: a result count or a view toggle.                          |
| `'aria-label'` | `string`    |          | Names the toolbar for screen readers, e.g. "Filter books".                             |
| `className`    | `string`    |          |                                                                                        |
