package obs

import (
	"context"

	"connectrpc.com/connect/v2"

	observabilityv1 "tools.xdoubleu.com/gen/observability/v1"
	platformrepositories "tools.xdoubleu.com/platform/api/repositories"
)

// Notification settings control which sources jobs.WeeklyDigestJob may email
// the admin about. They're global and name the admin's address; the gate leaves
// them to admins.

func (h *obsConnectHandler) GetNotificationSettings(
	ctx context.Context,
	_ *observabilityv1.GetNotificationSettingsRequest,
) (*observabilityv1.GetNotificationSettingsResponse, error) {
	resp, err := h.notificationSettings(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}
	resp.AdminEmail = h.deps.Config.NotifyEmailTo
	return resp, nil
}

// notificationSettings is shared by the Connect handler and MCP tool, which
// agents may use too: it leaves out the admin's address.
func (h *obsConnectHandler) notificationSettings(
	ctx context.Context,
) (*observabilityv1.GetNotificationSettingsResponse, error) {
	settings, err := h.deps.NotificationSettingsRepo.List(ctx)
	if err != nil {
		return nil, err
	}

	protoSettings := make([]*observabilityv1.NotificationSetting, len(settings))
	for i, s := range settings {
		protoSettings[i] = &observabilityv1.NotificationSetting{
			SourceKey: string(s.SourceKey),
			Enabled:   s.Enabled,
		}
	}

	return &observabilityv1.GetNotificationSettingsResponse{
		Settings:   protoSettings,
		AdminEmail: "",
	}, nil
}

func (h *obsConnectHandler) UpdateNotificationSettings(
	ctx context.Context,
	req *observabilityv1.UpdateNotificationSettingsRequest,
) (*observabilityv1.UpdateNotificationSettingsResponse, error) {
	source := platformrepositories.NotificationSource(req.GetSourceKey())
	if err := h.deps.NotificationSettingsRepo.SetEnabled(
		ctx, source, req.GetEnabled(),
	); err != nil {
		return nil, connect.NewError(connect.CodeInternal, err.Error()).WithCause(err)
	}

	return &observabilityv1.UpdateNotificationSettingsResponse{}, nil
}
