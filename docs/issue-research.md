# Research on an issue

[Українською](issue-review.uk.md#незалежне-дослідження)

Use an isolated test workspace and a non-sensitive question. Agent calls may incur charges. Keep secrets and personal correspondence out of prompts and evidence.

In **Issue review → Research**, describe the question, constraints and acceptance criteria. You can enter replies manually. To queue work, select **Choose agents** before recording the first finding.

| Mode | Required agents | Maximum calls including retries |
| --- | --- | --- |
| Quick | One investigator for A and B, plus an independent reviewer | 12 |
| Full | 18 distinct investigators, one synthesis lead and one independent reviewer | 32 |

## Set up a full study

1. Choose at least **20 different private agents** that you own, each bound to your own runtime in this workspace. Archived agents are unavailable. Assign three new investigators to each of A–F. No investigator can contribute to another team, summarize findings, decide or review.
2. Select **Fill required roles** to fill vacancies while keeping eligible selections. Connected agents take priority. Offline agents may queue. You can leave the decision to yourself or assign a separate decision-maker. A separate reserve reviewer can check a corrected decision. Both optional roles together bring the roster to 22.
3. Check all six teams, the synthesis lead and the reviewers. Confirm the roster and select **Start agent runs**. Filling the roster alone does not dispatch work.
4. Each turn uses a separate chat. Investigators see the question and a preset angle without previous proposals. The lead summarizes the three findings for each team and compares the approach with earlier summaries. A fresh reviewer checks the proposal before seeing the selection rationale, then audits the comparison and evidence.

One correction is allowed. A new reviewer checks it. Without a reserve, stop automation and continue manually with a fresh reviewer. A second request for changes leaves the issue unresolved. Two explicit retries are available across the study for technical failures. Pausing prevents subsequent turns. An issued task may still finish. Stopping ignores late replies. Approval records a decision and does not start implementation.

Existing full studies that reused three investigators remain readable. They do not resume automatically. Save the findings you need before resetting. Moving an issue to a different project clears Studio data, while the operator's private chats stay in their account.

Distinct agent IDs and fresh sessions separate the inputs supplied by Multica. Agents can still share a model, host or provider account. Use trusted runtimes and isolate their local permissions separately.
