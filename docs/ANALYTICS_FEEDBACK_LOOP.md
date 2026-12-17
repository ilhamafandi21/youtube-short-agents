# Analytics Feedback Loop — Design and Implementation Plan

## Purpose

Turn channel and video performance data into explainable recommendations for the next content cycle. Analytics must inform the strategy draft and idea backlog; it must never silently publish, change channel strategy, or schedule public uploads.

## Current baseline

The platform already has:
- Per-channel YouTube Analytics retrieval through the isolated engine workspace.
- Channel-level snapshots persisted in PostgreSQL, with up to 90 historical snapshots.
- Channel KPI and trend views in the dashboard.
- A per-channel video-performance endpoint and a dashboard view for its returned payload.

The video-performance response is currently presented as a raw JSON payload. The Go API now validates the engine response envelope, non-negative integer video count, top-performer array items as objects, insight array items as strings, malformed/trailing JSON, and a 4 MiB payload limit. It intentionally does not enforce optional metric fields or reporting-window assumptions before the pinned engine/provider contract is verified. This is input-contract validation only: the response is not yet normalized into per-video records or persisted as a time series, and the strategy pipeline does not yet consume measured performance as structured feedback.

## Target workflow

1. **Collect** — retrieve available video-level metrics for a connected channel using read-only YouTube Analytics access.
2. **Normalize** — map provider responses into a stable platform schema. Preserve the provider's reporting window and collection timestamp.
3. **Validate** — reject malformed, negative, non-finite, or unrecognized metric values. Missing metrics remain null; never convert missing data to zero.
4. **Persist** — store snapshots keyed by channel, video, reporting window, and collection time. Use an idempotent upsert key so refreshing the same reporting window does not create duplicate observations.
5. **Analyze** — calculate comparisons only when the required denominator and reporting window are available. Distinguish absolute counts from rates and avoid ranking videos with incomparable exposure windows.
6. **Recommend** — produce a small set of evidence-linked recommendations for topic, hook, duration, format, and publishing cadence. Each recommendation must include the observed evidence, sample/window, confidence, and limitations.
7. **Review** — add recommendations to a strategy-feedback draft. A human explicitly accepts, edits, or rejects each recommendation.
8. **Apply** — only accepted recommendations may update the channel strategy draft or idea backlog. Existing Master Orchestrator, approval, and publishing gates remain authoritative.

## Data model proposal

### video_analytics_snapshots

- `id` — UUID primary key.
- `channel_id` — platform channel foreign key.
- `video_id` — YouTube video ID.
- `reporting_start`, `reporting_end` — provider reporting window.
- `collected_at` — UTC collection timestamp.
- `views`, `likes`, `comments`, `shares` — nullable integer metrics when available.
- `estimated_minutes_watched`, `average_view_duration_seconds` — nullable numeric metrics when available.
- `average_view_percentage` — nullable numeric rate when available.
- `raw_payload` — sanitized JSON for traceability; must not contain OAuth credentials or tokens.
- Unique key: `(channel_id, video_id, reporting_start, reporting_end)`.

Do not assume CTR, impressions, retention curves, or subscriber conversion are available from every report. Add a metric only after confirming the upstream API dimension/metric combination and the operator's granted scope. Keep unsupported metrics absent/null rather than fabricating them.

### strategy_feedback

- `id` — UUID primary key.
- `channel_id` — platform channel foreign key.
- `created_at` — UTC timestamp.
- `status` — `draft`, `partially_accepted`, `accepted`, or `rejected`.
- `recommendations` — structured JSON array with recommendation type, proposed change, evidence references, reporting window, confidence, and caveats.
- `reviewed_at`, `reviewed_by` — nullable review metadata.

If the repository's existing migration conventions favor normalized child tables over JSON, use child rows for individual recommendations and decisions.

## Recommendation rules

- Compare videos only across equivalent or explicitly normalized reporting windows.
- Prefer within-channel baselines; do not compare raw view counts across channels of different size as if they were equivalent.
- Require a configurable minimum sample before producing a performance claim.
- Use medians/robust summaries when outliers could dominate the result.
- Label correlation as correlation; do not claim that a posting time or creative choice caused an outcome.
- Include the metric definition and reporting window in every recommendation.
- When data is sparse, return an explicit `insufficient_data` result and no recommendation.
- Do not generate recommendations from synthetic, test, private, or unverified video records.

## API proposal

- `POST /api/v1/channels/{channelId}/analytics/videos/refresh` — request a read-only refresh; enforce channel ownership and rate limits.
- `GET /api/v1/channels/{channelId}/analytics/videos/history` — list normalized snapshots with bounded date range and pagination.
- `POST /api/v1/channels/{channelId}/analytics/feedback/analyze` — compute a draft from persisted observations; no strategy mutation.
- `GET /api/v1/channels/{channelId}/analytics/feedback` — list feedback drafts.
- `POST /api/v1/channels/{channelId}/analytics/feedback/{feedbackId}/review` — accept/reject individual recommendations with an audit record.

Use the existing Bearer authentication, per-channel workspace isolation, Master Orchestrator safety boundary, and API response conventions. Do not expose engine credentials or raw OAuth tokens.

## Dashboard requirements

Replace the raw JSON-only presentation with:
- A sortable video table showing title, publish date, views, likes, comments, shares, and available watch-time/retention metrics.
- Clear reporting-window and last-refreshed labels.
- Explicit unavailable-data states.
- A video detail view with metric trends only when multiple comparable snapshots exist.
- A recommendation review panel showing evidence, confidence, caveats, and accept/reject controls.
- A visible distinction between a recommendation draft and an applied strategy change.

## Security and operational requirements

- Analytics access remains read-only.
- Enforce channel/workspace isolation on every read and write.
- Sanitize provider payloads before persistence and logs.
- Never log access tokens, refresh tokens, client secrets, or authorization headers.
- Add request throttling and bounded date ranges before enabling repeated refresh.
- Record recommendation review and application events in an audit trail.
- Keep publishing approval separate; accepting a strategy recommendation is not approval to upload or publish.

## Acceptance criteria

1. Unit tests cover normalization, null/missing metrics, invalid values, reporting-window comparisons, and insufficient sample handling.
2. PostgreSQL integration tests cover snapshot upsert idempotency, channel isolation, pagination, and feedback review state transitions.
3. API tests prove unauthenticated requests fail and one channel cannot read another channel's analytics or feedback.
4. Tests prove analysis only creates drafts and cannot mutate strategy or trigger production/upload.
5. Dashboard build and tests cover loading, empty, partial-data, error, and review states.
6. A live operator test confirms the exact metric set returned by the configured YouTube Analytics API; unsupported metrics remain unavailable.
7. End-to-end test demonstrates: collect → persist → analyze → human review → accepted strategy draft, with no automatic public publishing.

## Recommended implementation order

1. Inspect and document the actual video-performance response returned by the pinned engine and YouTube API.
2. Implement metric normalization and unit tests.
3. Add the PostgreSQL migration and idempotent repository methods.
4. Add authenticated, channel-scoped history endpoints and integration tests.
5. Build the analysis service with conservative sample/window rules.
6. Add feedback draft and human review endpoints with audit coverage.
7. Replace the dashboard JSON view with normalized video and recommendation review UI.
8. Run CI, then perform the live operator verification before enabling scheduled collection.

## Explicit non-goals

- No autonomous strategy mutation.
- No automatic public publishing or schedule changes.
- No cross-channel ranking based solely on raw view counts.
- No invented metrics when YouTube does not return them.
- No paid analytics provider or paid AI API required for the baseline implementation.
