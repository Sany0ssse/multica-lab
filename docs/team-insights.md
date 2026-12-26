# Team analytics

Open **Analytics → Team** in a workspace or use `/{workspaceSlug}/usage?tab=team`. The workspace's normal viewing time zone applies. Team analytics has independent date and project filters. No agent or external model runs when you view or export a report.

## Read the dashboard

- Choose an inclusive date range of 1–366 days, up to today. The default is the last 30 days or the shorter available history. A workspace history limit also applies to the comparison. If a full preceding period is unavailable, the comparison is omitted.
- Select a project or assignee to narrow the overview. Search and sort the comparison table separately. Searching the table leaves the report scope intact.
- Select a metric, point on the chart, age band or table value for matching issues. Select an assignee's name to see just their work. Open issue links to inspect status history, dependencies or comments.
- **Total** shows cumulative completions. **Pace** shows completions per chart interval. **Activity** uses authored events. Longer windows group consecutive dates into at most 45 equal-width buckets, with a possibly shorter last bucket. Selecting a bucket shows issues for that interval. The dashed series aligns the previous period by day offset.
- Heatmap cells run from the start to the end of the selected period. They group activity into up to 18 intervals. Intensity is relative to the busiest assignee interval in view.

## Definitions

**Completed** counts distinct issues currently in the done category whose most recent recorded transition to their current status falls in the period. If the matching timeline event is unavailable, the issue's recorded status change timestamp is used. Older installations may have initialized this timestamp on upgrade. Reopened and cancelled issues do not count as completed. Reporting uses the current project and assignee. Reassignment, reopening, visibility changes and deletion can change earlier figures.

**Open** includes both unstarted and started categories at query time. **Overdue** uses a due date strictly before today. **Blocked** includes the built-in blocked status and unresolved visible dependencies. One issue can satisfy both. Age counts calendar days from creation to today. Median completion time uses creation to completion. The current snapshot is labelled separately in historical reports.

**Activity** counts visible issue timeline changes and non-deleted comments or progress updates by their actual author during the selected period. Legacy task summaries and duplicate comment creation records are excluded. Commenting on another person's issue contributes to activity only. Active days count distinct local dates. These are counts of recorded actions, not hours or quality scores.

## Reports and privacy

**Create report** opens a preview for the current team or assignee. It includes a comparison, current risks, suggested next steps, issue links and daily counts. Export a Markdown report or a UTF-8 CSV of assignee totals. **Reviewed locally** marks only the exported Markdown document. It never writes an approval to a task, sends a message or stores a report on the server. Keep downloads with authorized readers since files can outlive workspace permissions.

`GET /api/dashboard/team` requires a human workspace member. Supply `from`, `to` and `tz`, plus an optional `project_id`. The server validates current membership, project visibility and agent access. Guest requests are refused. Private projects that the viewer cannot access contribute no issues, activities or blocker references. Unassigned issues and issues without an available assignee are grouped together. The endpoint returns display names, issue references, status and dates plus grouped counts. It excludes email addresses, comment bodies, activity payloads and issue descriptions.

The response is limited to 10,000 relevant issues and 50,000 grouped activity rows. Oversized responses fail as a whole. Narrow the date range or select a smaller project. No partial data is presented as a complete report.

## Verification

Run the following checks from their package directories.

- `server` — `go test ./internal/teaminsights`. To include the PostgreSQL test set `TEAM_INSIGHTS_TEST_DB` to a migrated, isolated test database. It creates local temporary tables in a rolled-back transaction.
- `packages/core` — `pnpm exec vitest run team-insights --maxWorkers=1`.
- `packages/views` — `pnpm exec vitest run team-insights dashboard/components/dashboard-page.test.tsx --maxWorkers=1`.
