package connect

import (
	"context"

	factoryv1 "tools.xdoubleu.com/gen/factory/v1"
	"tools.xdoubleu.com/gen/factory/v1/factoryv1connect"
	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
	"tools.xdoubleu.com/internal/platform/factory/internal/services"
	"tools.xdoubleu.com/internal/platform/factory/present"
)

type repoConnectHandler struct {
	app *Deps
}

var _ factoryv1connect.RepoServiceHandler = (*repoConnectHandler)(nil)

// harnessFromProto reads unspecified as Claude Code, what a runner that does not
// report one ran; an unknown value maps to one the service rejects.
func harnessFromProto(h factoryv1.Harness) domain.Harness {
	switch h {
	case factoryv1.Harness_HARNESS_CLAUDE_CODE, factoryv1.Harness_HARNESS_UNSPECIFIED:
		return domain.HarnessClaudeCode
	case factoryv1.Harness_HARNESS_OPENCODE:
		return domain.HarnessOpenCode
	}
	return domain.HarnessInvalid
}

func protoAccess(a services.RepoAccess) factoryv1.GitHubAccess {
	switch {
	case !a.Known:
		return factoryv1.GitHubAccess_GIT_HUB_ACCESS_UNSPECIFIED
	case a.Covered:
		return factoryv1.GitHubAccess_GIT_HUB_ACCESS_COVERED
	}
	return factoryv1.GitHubAccess_GIT_HUB_ACCESS_NOT_COVERED
}

func (h *repoConnectHandler) protoRepo(
	ctx context.Context,
	r *domain.Repo,
) *factoryv1.Repo {
	access := h.app.Services.Repos.Access(ctx, r)
	out := protoRepo(r)
	out.GithubAccess = protoAccess(access)
	out.GithubInstallUrl = access.InstallURL
	return out
}

func protoRepo(r *domain.Repo) *factoryv1.Repo {
	return &factoryv1.Repo{
		Id:                r.ID.String(),
		Owner:             r.Owner,
		Name:              r.Name,
		DefaultBranch:     r.DefaultBranch,
		AutoPickup:        r.AutoPickup,
		RequireReview:     r.RequireReview,
		AlertSecretSet:    r.AlertSecretHash != "",
		SentryProjects:    r.SentryProjects,
		RedPrLabel:        r.RedPRLabel,
		RedPrBranchPrefix: r.RedPRBranchPrefix,
		//nolint:gosec // bounded to 1..1440 by the service and the column
		TimeLimitMinutes: int32(r.TimeLimitMinutes),
	}
}

func repoInput(r *factoryv1.Repo) services.RepoInput {
	return services.RepoInput{
		Owner:             r.GetOwner(),
		Name:              r.GetName(),
		DefaultBranch:     r.GetDefaultBranch(),
		AutoPickup:        r.GetAutoPickup(),
		RequireReview:     r.GetRequireReview(),
		SentryProjects:    r.GetSentryProjects(),
		RedPRLabel:        r.GetRedPrLabel(),
		RedPRBranchPrefix: r.GetRedPrBranchPrefix(),
		TimeLimitMinutes:  int(r.GetTimeLimitMinutes()),
	}
}

func (h *repoConnectHandler) ListRepos(
	ctx context.Context,
	_ *factoryv1.ListReposRequest,
) (*factoryv1.ListReposResponse, error) {
	if _, err := actorFrom(ctx); err != nil {
		return nil, err
	}
	repos, err := h.app.Services.Repos.List(ctx)
	if err != nil {
		return nil, present.MapError(err)
	}
	out := make([]*factoryv1.Repo, len(repos))
	for i := range repos {
		out[i] = h.protoRepo(ctx, &repos[i])
	}
	return &factoryv1.ListReposResponse{Repos: out}, nil
}

func (h *repoConnectHandler) CreateRepo(
	ctx context.Context,
	req *factoryv1.CreateRepoRequest,
) (*factoryv1.CreateRepoResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	repo, err := h.app.Services.Repos.Create(ctx, actor, repoInput(req.GetRepo()))
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.CreateRepoResponse{Repo: h.protoRepo(ctx, repo)}, nil
}

func (h *repoConnectHandler) UpdateRepo(
	ctx context.Context,
	req *factoryv1.UpdateRepoRequest,
) (*factoryv1.UpdateRepoResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := present.ParseID(req.GetRepo().GetId())
	if err != nil {
		return nil, err
	}
	repo, err := h.app.Services.Repos.Update(ctx, actor, id, repoInput(req.GetRepo()))
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.UpdateRepoResponse{Repo: h.protoRepo(ctx, repo)}, nil
}

func (h *repoConnectHandler) ArchiveRepo(
	ctx context.Context,
	req *factoryv1.ArchiveRepoRequest,
) (*factoryv1.ArchiveRepoResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := present.ParseID(req.GetId())
	if err != nil {
		return nil, err
	}
	if _, err = h.app.Services.Repos.Archive(ctx, actor, id); err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.ArchiveRepoResponse{}, nil
}

func (h *repoConnectHandler) RegenerateAlertSecret(
	ctx context.Context,
	req *factoryv1.RegenerateAlertSecretRequest,
) (*factoryv1.RegenerateAlertSecretResponse, error) {
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	id, err := present.ParseID(req.GetId())
	if err != nil {
		return nil, err
	}
	secret, err := h.app.Services.Repos.RegenerateAlertSecret(ctx, actor, id)
	if err != nil {
		return nil, present.MapError(err)
	}
	return &factoryv1.RegenerateAlertSecretResponse{Secret: secret}, nil
}
