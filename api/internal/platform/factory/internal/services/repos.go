package services

import (
	"context"
	"crypto/subtle"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

const (
	maxBranchLen    = 255
	maxRepoLabelLen = 50
	minTimeLimit    = 1
	maxTimeLimit    = 1440
)

var (
	ownerPattern  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	namePattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	branchPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
	// sentryProjectPattern is a Sentry project slug.
	sentryProjectPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,99}$`)
)

type RepoService struct {
	repo   RepoStore
	github *GitHubRef
}

// NewRepoService is the repo rules over a store, for callers that need no other
// service.
func NewRepoService(repo RepoStore) *RepoService {
	return &RepoService{repo: repo, github: nil}
}

// RepoInput is the editable part of a repo.
type RepoInput struct {
	Owner             string
	Name              string
	DefaultBranch     string
	TimeLimitMinutes  int
	AutoPickup        bool
	RequireReview     bool
	SentryProjects    []string
	RedPRLabel        string
	RedPRBranchPrefix string
}

// validBranch accepts the characters git allows in the common cases, and
// refuses what git rejects as a ref name or could be read as a git option.
func validBranch(b string) bool {
	if len(b) > maxBranchLen ||
		!branchPattern.MatchString(b) ||
		strings.HasPrefix(b, "-") ||
		strings.HasPrefix(b, "/") ||
		strings.HasSuffix(b, "/") ||
		strings.HasSuffix(b, ".") ||
		strings.Contains(b, "..") ||
		strings.Contains(b, "//") {
		return false
	}
	for _, part := range strings.Split(b, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

// normaliseRepo trims and validates in, defaulting an unset branch to main,
// harness to Claude Code and time limit to 60 minutes.
func normaliseRepo(in RepoInput) (RepoInput, error) {
	in.Owner = strings.TrimSpace(in.Owner)
	in.Name = strings.TrimSpace(in.Name)
	in.DefaultBranch = strings.TrimSpace(in.DefaultBranch)

	switch {
	case !ownerPattern.MatchString(in.Owner):
		return in, badRequest("invalid owner")
	case !namePattern.MatchString(in.Name) || in.Name == "." || in.Name == "..":
		return in, badRequest("invalid repo name")
	}
	if in.DefaultBranch == "" {
		in.DefaultBranch = "main"
	}
	if !validBranch(in.DefaultBranch) {
		return in, badRequest("invalid default branch")
	}
	projects, ok := cleanSentryProjects(in.SentryProjects)
	if !ok {
		return in, badRequest("invalid Sentry project slug")
	}
	in.SentryProjects = projects
	in.RedPRLabel = strings.TrimSpace(in.RedPRLabel)
	in.RedPRBranchPrefix = strings.TrimSpace(in.RedPRBranchPrefix)
	switch {
	case utf8.RuneCountInString(in.RedPRLabel) > maxRepoLabelLen:
		return in, badRequest("red PR label is too long")
	case in.RedPRBranchPrefix != "" && (len(in.RedPRBranchPrefix) > maxBranchLen ||
		!branchPattern.MatchString(in.RedPRBranchPrefix)):
		return in, badRequest("invalid red PR branch prefix")
	}
	if in.TimeLimitMinutes == 0 {
		in.TimeLimitMinutes = defaultTimeLimit
	}
	if in.TimeLimitMinutes < minTimeLimit || in.TimeLimitMinutes > maxTimeLimit {
		return in, badRequest("time limit must be 1 to 1440 minutes")
	}
	return in, nil
}

const defaultTimeLimit = 60

// cleanSentryProjects trims the slugs, drops blanks and duplicates, and
// reports false when one is not a valid slug. The result is never nil.
func cleanSentryProjects(in []string) ([]string, bool) {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, p := range in {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		if !sentryProjectPattern.MatchString(p) {
			return nil, false
		}
		seen[p] = true
		out = append(out, p)
	}
	return out, true
}

func repoFrom(id uuid.UUID, in RepoInput) models.Repo {
	return models.Repo{
		ID:                id,
		Owner:             in.Owner,
		Name:              in.Name,
		DefaultBranch:     in.DefaultBranch,
		TimeLimitMinutes:  in.TimeLimitMinutes,
		AutoPickup:        in.AutoPickup,
		RequireReview:     in.RequireReview,
		SentryProjects:    in.SentryProjects,
		RedPRLabel:        in.RedPRLabel,
		RedPRBranchPrefix: in.RedPRBranchPrefix,
		AlertSecretHash:   "",
		ArchivedAt:        nil,
		CreatedAt:         time.Time{},
		UpdatedAt:         time.Time{},
	}
}

// activeRepo is nil for an active repo and a conflict for an archived one.
func activeRepo(repo *models.Repo) error {
	if repo.Archived() {
		return conflict("this repo was removed from the board")
	}
	return nil
}

// Archive removes a repo from the board: it leaves the list, its tasks stay
// readable but read-only, its routines are disabled, its queued jobs are
// cancelled and nothing is picked up for it. Archiving twice is a no-op.
func (s *RepoService) Archive(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
) (*models.Repo, error) {
	if err := requireSettingsWriter(actor); err != nil {
		return nil, err
	}
	return s.repo.Archive(ctx, id)
}

// RegenerateAlertSecret replaces the repo's alert webhook secret and returns it;
// only its hash is kept, so this is the one time it can be read.
func (s *RepoService) RegenerateAlertSecret(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
) (string, error) {
	if err := requireSettingsWriter(actor); err != nil {
		return "", err
	}
	secret, err := newToken()
	if err != nil {
		return "", err
	}
	if _, err = s.repo.SetAlertSecretHash(ctx, id, hashSecret(secret)); err != nil {
		return "", err
	}
	return secret, nil
}

// AlertSecretValid reports whether secret is the alert webhook secret of the
// active repo. A repo without one, an archived or an unknown repo never matches.
func (s *RepoService) AlertSecretValid(
	ctx context.Context,
	id uuid.UUID,
	secret string,
) bool {
	repo, err := s.repo.Get(ctx, id)
	if err != nil || repo.Archived() || repo.AlertSecretHash == "" || secret == "" {
		return false
	}
	return subtle.ConstantTimeCompare(
		[]byte(hashSecret(secret)), []byte(repo.AlertSecretHash)) == 1
}

// Access is whether the App's installation covers repo.
func (s *RepoService) Access(ctx context.Context, repo *models.Repo) RepoAccess {
	return repoAccess(ctx, s.github.Get(), repo)
}

// List returns every configured repo.
func (s *RepoService) List(ctx context.Context) ([]models.Repo, error) {
	return s.repo.List(ctx)
}

// requireSettingsWriter allows only a browser session to change a repo's
// settings: its setup commands and instructions drive what the sandbox runs,
// so a bearer token never may.
func requireSettingsWriter(actor models.Actor) error {
	if !actor.Browser {
		return forbidden("repo settings can only be changed in a browser session")
	}
	return nil
}

// Create adds a repo; a repeated owner/name is a conflict.
func (s *RepoService) Create(
	ctx context.Context,
	actor models.Actor,
	in RepoInput,
) (*models.Repo, error) {
	if err := requireSettingsWriter(actor); err != nil {
		return nil, err
	}
	in, err := normaliseRepo(in)
	if err != nil {
		return nil, err
	}
	return s.repo.Create(ctx, repoFrom(uuid.Nil, in))
}

// Update replaces every setting of a repo. Unlike Create it applies no
// defaults: a field left unset would silently overwrite the stored value.
func (s *RepoService) Update(
	ctx context.Context,
	actor models.Actor,
	id uuid.UUID,
	in RepoInput,
) (*models.Repo, error) {
	if err := requireSettingsWriter(actor); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.DefaultBranch) == "" ||
		in.TimeLimitMinutes == 0 {
		return nil, badRequest("default branch and time limit are required")
	}
	in, err := normaliseRepo(in)
	if err != nil {
		return nil, err
	}
	return s.repo.Update(ctx, repoFrom(id, in))
}

// modelPattern is an OpenRouter model id, "vendor/model" with an optional tag and an
// optional leading "~" for its latest-alias ids. It goes into the runner's argv, so it
// can't start with a dash or hold spaces.
var modelPattern = regexp.MustCompile(
	`^~?[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._:-]*$`,
)

const maxModelLen = 100

// checkModel enforces that OpenCode has an OpenRouter model and Claude Code none.
func checkModel(harness models.Harness, model string) error {
	switch {
	case harness == models.HarnessOpenCode && model == "":
		return badRequest("OpenCode needs an OpenRouter model, such as vendor/model")
	case harness == models.HarnessOpenCode &&
		(len(model) > maxModelLen || !modelPattern.MatchString(model)):
		return badRequest("the model must look like vendor/model")
	case harness == models.HarnessClaudeCode && model != "":
		return badRequest("Claude Code chooses its own model")
	}
	return nil
}
