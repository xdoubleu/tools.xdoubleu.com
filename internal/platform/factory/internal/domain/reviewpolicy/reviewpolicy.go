// Package reviewpolicy is the one place the require-review setting turns into a
// decision. It imports nothing, so every module can use it.
package reviewpolicy

// Decision is what a repo's require-review setting asks of a pull request.
type Decision struct {
	// HumanReview leaves the pull request for a person to merge.
	HumanReview bool
	// Reviewer is who to ask for that review; empty asks nobody.
	Reviewer string
}

// For decides for a repo of owner.
func For(requireReview bool, owner string) Decision {
	if !requireReview {
		return Decision{HumanReview: false, Reviewer: ""}
	}
	return Decision{HumanReview: true, Reviewer: owner}
}
