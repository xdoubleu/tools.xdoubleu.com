// Package services holds the polls rules; storage sits behind Repository.
package services

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"tools.xdoubleu.com/apps/polls/api/internal/domain"
	"tools.xdoubleu.com/internal/platform/auth"
)

const (
	maxTitleRunes = 200
	// MaxNameRunes caps a voter's name.
	MaxNameRunes = 50
	maxOptions   = 40
	// MaxVotes caps the votes one poll accepts, so a leaked link cannot grow it
	// without bound.
	MaxVotes = 200
	tokenLen = 32
)

// ErrInvalid marks input a caller can fix.
var ErrInvalid = errors.New("invalid")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Repository is the storage the service depends on. Owner methods are scoped to
// ownerID and report another user's rows as database.ErrResourceNotFound.
type Repository interface {
	CreatePoll(
		ctx context.Context,
		ownerID, title, token string,
		hideParticipants bool,
		closesAt *time.Time,
		startTimes []time.Time,
	) (domain.Poll, error)
	SetDeadline(
		ctx context.Context, ownerID string, id uuid.UUID, closesAt *time.Time,
	) error
	ClosePoll(ctx context.Context, ownerID string, id uuid.UUID) error
	ListPolls(ctx context.Context, ownerID string) ([]domain.Poll, error)
	GetPoll(ctx context.Context, ownerID string, id uuid.UUID) (domain.Poll, error)
	GetPollByToken(ctx context.Context, token string) (domain.Poll, error)
	CreateVote(
		ctx context.Context,
		pollID uuid.UUID,
		name, secretHash string,
		answers []domain.VoteAnswer,
		maxVotes int,
	) (domain.Vote, error)
	UpdateVote(
		ctx context.Context,
		pollID, voteID uuid.UUID,
		secretHash, name string,
		answers []domain.VoteAnswer,
	) (domain.Vote, error)
}

type Services struct {
	Auth  auth.Service
	Polls *PollsService
}

func New(repo Repository, authService auth.Service) *Services {
	return &Services{Auth: authService, Polls: NewPollsService(repo)}
}

type PollsService struct {
	repo Repository
	now  func() time.Time
}

func NewPollsService(repo Repository) *PollsService {
	return &PollsService{repo: repo, now: time.Now}
}

// IsClosed reports whether the poll refuses votes now. The deadline is checked
// on read, so no job has to close polls.
func (s *PollsService) IsClosed(p domain.Poll) bool {
	return p.IsClosed(s.now())
}

// randomToken is 256 random bits, URL-safe.
func randomToken() (string, error) {
	b := make([]byte, tokenLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func validText(field, s string, limit int) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", invalid("%s is required", field)
	}
	if utf8.RuneCountInString(s) > limit {
		return "", invalid("%s is longer than %d characters", field, limit)
	}
	return s, nil
}

// CreatePoll makes a poll with a fresh share token and an optional deadline.
// Options are start times; duplicates are rejected.
func (s *PollsService) CreatePoll(
	ctx context.Context,
	ownerID, title string,
	hideParticipants bool,
	closesAt *time.Time,
	startTimes []time.Time,
) (domain.Poll, error) {
	if closesAt != nil && !closesAt.After(s.now()) {
		return domain.Poll{}, invalid("the deadline must be in the future")
	}
	title, err := validText("title", title, maxTitleRunes)
	if err != nil {
		return domain.Poll{}, err
	}
	if len(startTimes) == 0 {
		return domain.Poll{}, invalid("a poll needs at least one option")
	}
	if len(startTimes) > maxOptions {
		return domain.Poll{}, invalid("a poll has at most %d options", maxOptions)
	}
	seen := make(map[int64]bool, len(startTimes))
	for _, at := range startTimes {
		if seen[at.UnixNano()] {
			return domain.Poll{}, invalid("duplicate option %s", at.Format(time.RFC3339))
		}
		seen[at.UnixNano()] = true
	}
	token, err := randomToken()
	if err != nil {
		return domain.Poll{}, err
	}
	return s.repo.CreatePoll(
		ctx, ownerID, title, token, hideParticipants, closesAt, startTimes,
	)
}

func (s *PollsService) ListPolls(
	ctx context.Context,
	ownerID string,
) ([]domain.Poll, error) {
	return s.repo.ListPolls(ctx, ownerID)
}

func (s *PollsService) GetPoll(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
) (domain.Poll, error) {
	return s.repo.GetPoll(ctx, ownerID, id)
}

// SetDeadline changes the owner's poll deadline; nil removes it. A poll the
// owner closed by hand stays closed.
func (s *PollsService) SetDeadline(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
	closesAt *time.Time,
) (domain.Poll, error) {
	if closesAt != nil && !closesAt.After(s.now()) {
		return domain.Poll{}, invalid("the deadline must be in the future")
	}
	if err := s.repo.SetDeadline(ctx, ownerID, id, closesAt); err != nil {
		return domain.Poll{}, err
	}
	return s.repo.GetPoll(ctx, ownerID, id)
}

// ClosePoll closes the owner's poll now.
func (s *PollsService) ClosePoll(
	ctx context.Context,
	ownerID string,
	id uuid.UUID,
) (domain.Poll, error) {
	if err := s.repo.ClosePoll(ctx, ownerID, id); err != nil {
		return domain.Poll{}, err
	}
	return s.repo.GetPoll(ctx, ownerID, id)
}

// GetSharedPoll reads a poll by share token. The token is the only credential.
func (s *PollsService) GetSharedPoll(
	ctx context.Context,
	token string,
) (domain.Poll, error) {
	return s.repo.GetPollByToken(ctx, token)
}

// CastVote adds a vote and returns it with the secret that edits it later; the
// secret is not stored, only its hash.
func (s *PollsService) CastVote(
	ctx context.Context,
	token, name string,
	answers []domain.VoteAnswer,
) (domain.Vote, string, error) {
	name, err := validText("name", name, MaxNameRunes)
	if err != nil {
		return domain.Vote{}, "", err
	}
	poll, err := s.repo.GetPollByToken(ctx, token)
	if err != nil {
		return domain.Vote{}, "", err
	}
	if s.IsClosed(poll) {
		return domain.Vote{}, "", domain.ErrPollClosed
	}
	if err = checkAnswers(poll, answers); err != nil {
		return domain.Vote{}, "", err
	}
	secret, err := randomToken()
	if err != nil {
		return domain.Vote{}, "", err
	}
	pollID, err := uuid.Parse(poll.ID)
	if err != nil {
		return domain.Vote{}, "", err
	}
	vote, err := s.repo.CreateVote(
		ctx, pollID, name, hashSecret(secret), answers, MaxVotes,
	)
	if err != nil {
		return domain.Vote{}, "", err
	}
	return vote, secret, nil
}

// UpdateVote replaces a vote's name and answers when secret is the one CastVote
// returned for it.
func (s *PollsService) UpdateVote(
	ctx context.Context,
	token string,
	voteID uuid.UUID,
	secret, name string,
	answers []domain.VoteAnswer,
) (domain.Vote, error) {
	name, err := validText("name", name, MaxNameRunes)
	if err != nil {
		return domain.Vote{}, err
	}
	poll, err := s.repo.GetPollByToken(ctx, token)
	if err != nil {
		return domain.Vote{}, err
	}
	if s.IsClosed(poll) {
		return domain.Vote{}, domain.ErrPollClosed
	}
	if err = checkAnswers(poll, answers); err != nil {
		return domain.Vote{}, err
	}
	pollID, err := uuid.Parse(poll.ID)
	if err != nil {
		return domain.Vote{}, err
	}
	return s.repo.UpdateVote(ctx, pollID, voteID, hashSecret(secret), name, answers)
}

// checkAnswers requires exactly one answer for each of the poll's options.
func checkAnswers(poll domain.Poll, answers []domain.VoteAnswer) error {
	if len(answers) != len(poll.Options) {
		return invalid("answer every option exactly once")
	}
	valid := make(map[string]bool, len(poll.Options))
	for _, o := range poll.Options {
		valid[o.ID] = true
	}
	for _, a := range answers {
		if !valid[a.OptionID] {
			return invalid("unknown option %s", a.OptionID)
		}
		delete(valid, a.OptionID)
		switch a.Answer {
		case domain.AnswerYes, domain.AnswerMaybe, domain.AnswerNo:
		default:
			return invalid("answer must be yes, maybe or no")
		}
	}
	return nil
}
