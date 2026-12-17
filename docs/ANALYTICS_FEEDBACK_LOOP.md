# Analytics Feedback Loop — Autonomous Operations

## Objective

Analytics is an operational feedback signal. The default configured workflow is autonomous: collect real YouTube metrics, validate them, persist observations, compare equivalent reporting windows, and adjust production cadence within fixed safety bounds. It must not invent missing metrics, treat correlation as causation, bypass quality/evidence checks, or override the Master Orchestrator.

## Implemented data path

1. **Collect** — the background collector runs at a configurable interval (default 6 hours) for active channels with an enabled automation policy and ready engine workspace. Collection also requires Master Orchestrator ON.
2. **Normalize and validate** — channel and per-video responses are checked against the pinned engine contract. Simulated video reports and reports without valid reporting periods are excluded. Negative/non-finite metrics are rejected; unavailable metrics remain NULL.
3. **Persist** — channel snapshots are retained as a bounded history. Video snapshots use an idempotent unique key of channel, video, and reporting window, preserving the raw report payload without credentials.
4. **Analyze** — adaptive cadence compares the two latest reporting windows that each contain at least three scored videos. Only video IDs present in both windows are included, and reporting-window lengths must match.
5. **Discover and learn** — the engine checks the channel uploads playlist every 6 hours, discovers up to five recent uploads, and analyzes each real video at most once per 24 hours. Attempts are idempotent per video/reporting window and use bounded exponential backoff (30 minutes to 6 hours). Successful analysis feeds the existing ChannelLearningEngine and creates evidence-backed recommendations.
6. **Apply strategy learning** — when channel auto-generation is enabled, only high-confidence recommendations for format, length, hook, and title are auto-approved, and KPI-aligned pillar allocation is also eligible; both comparison groups must contain at least four videos. Approved learnings are supplied to future autonomous content plans; low-confidence, packaging experiments, and recommendations without matched evidence remain pending.
7. **Apply cadence** — if the current median score is at least 15% higher than the previous median, enabled schedules move 30 minutes faster. If it is at least 15% lower, schedules move 30 minutes slower. Changes are bounded to 120–43,200 minutes (2 hours–30 days), persisted transactionally, and protected by a unique audit key so the same pair of windows cannot adjust a schedule twice.
8. **Audit** — the per-channel history endpoint exposes prior interval, new interval, medians, matched sample count, reporting windows, and timestamp.

## Adaptive cadence API

- `GET /api/v1/channels/{channelId}/analytics/videos/history` — normalized video snapshots with bounded date range and pagination.
- `GET /api/v1/channels/{channelId}/automation/cadence/history` — bounded audit history for automatic schedule adjustments.

## Guardrails

- Master Orchestrator OFF prevents cadence changes.
- Channel must be active, automation policy enabled, and auto-generation enabled.
- At least three matching video IDs with non-null performance scores are required in both windows.
- Windows must have equal duration; sparse or incomparable data produces no action.
- A zero baseline produces no action because percentage change is undefined.
- The algorithm uses within-channel median performance scores, not cross-channel raw view comparisons.
- A change is limited to 30 minutes per pair of reporting windows and cannot cross the schedule bounds.
- Duplicate collector runs cannot apply the same adjustment twice.
- Cadence changes affect the schedule interval; they do not publish content or bypass upload limits, fact-check, rights, or evidence gates.

## Known upstream data limitation

The pinned engine's autonomous discovery currently inspects up to five recent uploads per discovery cycle and returns up to five analyzed reports, rather than a complete channel inventory. Therefore adaptive cadence and strategy learning are intentionally conservative. A complete inventory endpoint is still required before broader performance analysis is reliable.

## Remaining autonomous feedback work

- Build a complete video inventory and stable reporting-window collection, rather than relying only on the current top-performer subset.
- Evaluate topic, hook, duration, format, and audience signals only where the required YouTube metrics are available and comparable.
- Expand autonomous learning beyond current dimensions to topic selection and audience-demand signals after complete video inventory and stronger matched evidence are available.
- Add an explicit audit view for auto-approved learning recommendations and strategy-plan decisions. The dashboard now exposes per-video learning state, attempts, last attempt, and last error.
- Add quota-aware scheduling, provider retry/backoff, dead-letter handling, and operational alerting.
- Media provenance is now captured by the pinned engine and checked by the publisher: Pexels/Pixabay stock license metadata, or AI provider/model metadata with explicit per-channel consent. Unknown/simulated assets remain blocked.
- Verify live OAuth, real analytics collection, and upload behavior using an operator-controlled test channel.

## Acceptance criteria

1. Missing metrics remain NULL; simulated or invalid-window records never influence decisions.
2. Unit tests cover median comparison, minimum matched sample, unequal windows, and threshold behavior.
3. PostgreSQL integration tests cover adjustment bounds, idempotency, audit history, and Master OFF behavior.
4. Dashboard/API callers can inspect the audit trail without access to engine credentials.
5. Live operator verification confirms the metrics and reporting windows returned by the configured YouTube Analytics API.
6. Strategy feedback remains bounded and cannot bypass the existing evidence, rights, upload quota, or Master Orchestrator controls.

## Non-goals

- No invented analytics or fabricated performance scores.
- No claim that cadence changes caused performance changes.
- No cross-channel ranking based only on raw views.
- No paid analytics or AI API is required for the default implementation.
- No automatic override of YouTube consent, platform policy, or asset rights requirements.
