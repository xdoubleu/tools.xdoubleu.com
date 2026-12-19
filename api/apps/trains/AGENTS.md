# apps/trains/ → [irail](../../../docs/trains/engineering/irail.md)

- Everything goes through `pkg/irail`; handlers never call iRail directly.
- **A cancelled train (`cancelled`) is not a skipped stop (`skipped`)**: conflating them fakes cancellations.
- A `journey_id` carries the iRail vehicle id, never a stored row id.
