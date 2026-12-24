package services

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"tools.xdoubleu.com/apps/internal/domain/consumption"
	"tools.xdoubleu.com/apps/taste/api/internal/domain"
)

const (
	// picksPerList is how many picks the generator proposes per domain and
	// track; verification and ranking cut them to keepPerList.
	picksPerList = 5
	// maxFeedback caps the earlier picks' feedback in the generator's input.
	maxFeedback = 60
	// maxAlreadySuggested caps the earlier picks listed as already suggested.
	maxAlreadySuggested = 100
	// maxStories caps the stories already met, newest first.
	maxStories = 400
)

// storyDomains are the domains whose items tell a story an adaptation retells.
//
//nolint:gochecknoglobals // read-only lookup table
var storyDomains = map[consumption.Domain]bool{
	consumption.DomainBooks:    true,
	consumption.DomainMovies:   true,
	consumption.DomainSeries:   true,
	consumption.DomainGames:    true,
	consumption.DomainFeeds:    false,
	consumption.DomainPodcasts: false,
}

// feedbackLabels say what each feedback means to the generator.
//
//nolint:gochecknoglobals // read-only lookup table
var feedbackLabels = map[string]string{
	domain.FeedbackHit:           "hit, loved it",
	domain.FeedbackMiss:          "miss, didn't like it",
	domain.FeedbackNotInterested: "not interested",
	domain.FeedbackKnown:         "already knew it",
	domain.FeedbackSeen:          "already watched or read it",
}

func generatorPrompt(domains []consumption.Domain) string {
	names := make([]string, len(domains))
	for i, d := range domains {
		names[i] = string(d)
	}
	return fmt.Sprintf(`You recommend what one person should read, play, watch `+
		`and listen to next.

First imagine four taste neighbours: people whose history and profile closely `+
		`match this person's but who differ in temperament.
- The purist goes deeper into exactly what the person loves.
- The explorer crosses into adjacent genres, forms and media.
- The contrarian champions underrated but well-reviewed work, non-English `+
		`work included.
- The curator tracks what is new and acclaimed right now.
Let each neighbour propose picks, then merge them.

Search the web: for recent releases, underrated work, "if you liked X" `+
		`discussions and reviews, and to confirm each title exists as you name it. `+
		`Well-known work they haven't logged is fine: prefer picks with a real `+
		`audience over obscure ones few people have read, watched, played or `+
		`followed. Never propose anything in their history or in the "already `+
		`suggested" list. `+
		`Never propose an adaptation, retelling or remake, in any medium, of a `+
		`story under "Stories already met": they would only go through the same `+
		`story again. The exception is a story marked "big fan": then an `+
		`adaptation is welcome, and its why says so. Sequels and spin-offs that `+
		`tell a new story are fine. `+
		`Learn from the feedback on earlier picks: lean into the directions that `+
		`were hits, especially on the broaden track, and away from the misses.

Two tracks:
- more: more of what they demonstrably like.
- broaden: deliberate stretches toward something their taste suggests they `+
		`would enjoy but have not explored. These may be motivated by a different `+
		`domain, e.g. a podcast because of the books they love.

Cover these domains: %s. Propose up to %d picks per domain and track. For `+
		`feeds, propose blogs, newsletters or sites with a feed and give the site `+
		`URL; leave url empty for every other domain. Give the title exactly as `+
		`published, the main creator (author, studio, director or host), the `+
		`release year or 0 when unsure, one sentence of why addressed to the `+
		`person that names specific items from their history, which neighbour `+
		`proposed it, and a score from 0 to 100: how likely they are to enjoy it `+
		`given their profile. On the broaden track also reward how well it `+
		`stretches them in a direction they are likely to welcome, and penalise `+
		`picks that are really "more of the same". Score honestly: a spread of `+
		`scores is more useful than all high ones. Also give its reach, judged `+
		`from what your searches show: niche (a small following), known, `+
		`popular, or unknown.

Write the picks as a plain list, one per pick, with every field above. A `+
		`later step turns your list into structured data, so don't write JSON.`,
		strings.Join(names, ", "), picksPerList)
}

// formatterPrompt tells the format call to only restructure the research.
const formatterPrompt = `Turn the recommendations below into the requested ` +
	`JSON. Keep every pick exactly as written: do not add, drop, merge or ` +
	`reword any, and keep each why, neighbour, score and reach as given. Use ` +
	`year 0 when none is given, an empty url when there is none and reach ` +
	`unknown when none is given.`

func generatorInput(
	events []consumption.Event,
	profile *domain.Profile,
	previous, touched []domain.Recommendation,
	now time.Time,
) string {
	var b strings.Builder
	if profile != nil && profile.Sections != nil {
		p := profile.Sections
		fmt.Fprintf(&b, "## Profile\n%s\n", p.Summary)
		writeList(&b, "Knows", p.Know)
		writeList(&b, "Likes", p.Like)
		writeList(&b, "Drifting toward", p.Drifting)
		writeList(&b, "Bounces off", p.Bounce)
		b.WriteString("\n")
	}
	b.WriteString("## History\n")
	b.WriteString(Digest(events, now))
	writeStories(&b, events)
	if len(previous) > 0 {
		b.WriteString("\n## Already suggested\n")
		for _, r := range previous {
			fmt.Fprintf(&b, "- %s (%s)\n", r.Title, r.Domain)
		}
	}
	n := 0
	for _, r := range touched {
		if r.Feedback == domain.FeedbackNone || n == maxFeedback {
			continue
		}
		if n == 0 {
			b.WriteString("\n## Feedback on earlier picks\n")
		}
		n++
		fmt.Fprintf(&b, "- %s (%s, %s): %s\n",
			r.Title, r.Domain, r.Track, feedbackLabels[r.Feedback])
	}
	return b.String()
}

// writeStories lists every book, movie, series and game in events, newest
// first, marking the strongly liked ones "big fan".
func writeStories(b *strings.Builder, events []consumption.Event) {
	stories := slices.DeleteFunc(slices.Clone(events), func(e consumption.Event) bool {
		return !storyDomains[e.Domain]
	})
	if len(stories) == 0 {
		return
	}
	SortNewestFirst(stories)
	b.WriteString("\n## Stories already met\n")
	for _, e := range stories[:min(len(stories), maxStories)] {
		fan := ""
		if e.Signal == consumption.StrongPositive {
			fan = "big fan: "
		}
		fmt.Fprintf(b, "- %s (%s, %s%s)\n", e.Title, e.Domain, fan, e.Reason)
	}
}

func writeList(b *strings.Builder, heading string, items []string) {
	if len(items) > 0 {
		fmt.Fprintf(b, "%s: %s\n", heading, strings.Join(items, "; "))
	}
}

func candidatesSchema() map[string]any {
	str := typeSchema("string")
	pick := objectSchema(map[string]any{
		"domain": enumSchema(
			"books", "feeds", "games", "movies", "series", "podcasts",
		),
		"track":     enumSchema(domain.TrackMore, domain.TrackBroaden),
		"title":     str,
		"creator":   str,
		"year":      typeSchema("integer"),
		"url":       str,
		"why":       str,
		"neighbour": str,
		"score":     typeSchema("integer"),
		"reach": enumSchema(
			reachNiche, reachKnown, reachPopular, reachUnknown,
		),
	})
	return objectSchema(map[string]any{"picks": arraySchema(pick)})
}
