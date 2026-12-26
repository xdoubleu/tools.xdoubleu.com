// Package slacktext prepares text for a Slack message.
package slacktext

import "strings"

// Escape makes text safe to put in a Slack message: Slack reads <...> as a link
// or a mention (<!channel>), so the brackets and & are escaped.
func Escape(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}
