# Notifications and analytics

What messages users get, and what usage is recorded.

## Intent

- No push notifications anywhere: they interrupt. Apps reach users through their pages, the Today summary and opt-out emails.
- An admin digest per domain, so each can be filtered or muted on its own. A digest with nothing to report still sends a short all-clear, so a missing email means the job stopped.
- Product analytics and session replay are on for every family member, with a passive notice in settings and no opt-out. Every family member has their own account, so friction can be traced per person and device.

## Constraints

- Replays use the analytics vendor's default masking only.
- Monitoring alerts in real time go through the factory, not email.

## Not

- One combined digest: two audiences couldn't filter or mute separately.
- A consent gate or opt-out: a deliberate choice for a family platform.
- Anonymous analytics: loses per-person, cross-device correlation.
