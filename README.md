<!-- Modified by Multica community fork contributors. -->

<p align="center">
  <img alt="Multica" src="apps/web/public/favicon.svg" width="82" height="82">
</p>

<h1 align="center">Multica</h1>
<p align="center">Review work, compare research, run local models and track team progress.</p>
<p align="center">
  <a href="SELF_HOSTING.md">Self-host</a> ·
  <a href="docs/issue-review.uk.md">Українською</a> ·
  <a href="docs/issue-research.md">Research</a> ·
  <a href="docs/browser-checks.md">Browser checks</a> ·
  <a href="docs/local-models.md">Local models</a> ·
  <a href="docs/team-insights.md">Team reports</a>
</p>

[![Multica team overview showing completed work, open issues and activity over 30 days](docs/assets/preview/team.png)](docs/assets/preview/team.png)

> [!WARNING]
> **Тестова збірка.** На реальних робочих завданнях її ще не перевіряли. Можливі збої й втрата даних. Тестуйте на копіях в окремому середовищі й перевіряйте дії агентів.
>
> **Test build.** Untested in real-world workflows. Failures and data loss are possible. Use disposable data in isolation and review agent actions before approving them.

## Review a release

> A team wants to ship a workspace redesign. Which layout should it choose, how does it behave on a phone, and which work still needs attention?

| [Research assignments](docs/issue-research.md) | [Individual reports](docs/team-insights.md) |
| --- | --- |
| [![Full research assignments across six teams](docs/assets/preview/research.png)](docs/assets/preview/research.png) | [![Details for a selected team member](docs/assets/preview/member.png)](docs/assets/preview/member.png) |
| Assign 18 different investigators across six teams. Reserve separate agents for synthesis and review. | Inspect workload, completion times and blockers. Review the report before exporting Markdown or CSV. |

| [Browser checks](docs/browser-checks.md) | [Local models](docs/local-models.md) |
| --- | :---: |
| [![Desktop and mobile checks with motion evidence](docs/assets/preview/browser.png)](docs/assets/preview/browser.png) | [![Local model manager with sample registry entries](docs/assets/preview/models.png)](docs/assets/preview/models.png)<br><br><a href="docs/assets/preview/models-settings.png"><img alt="Context length and GPU settings" width="238" src="docs/assets/preview/models-settings.png"></a> |
| Run Chromium against a staged build. Inspect layout, motion and reduced motion before closing the issue. | Import GGUF files, set context and GPU layers, then check tool support. |

These screenshots show the running web app with fictional people, issues, agents and model records. The browser check used a synthetic page. No model or research agent ran for the screenshots. Select an image to view it at full size.

Built on [Multica](https://github.com/multica-ai/multica) at [1ff0390](https://github.com/multica-ai/multica/tree/1ff039024ad084dfeeccc0f2b68bd0fefef704e9). This is an unofficial community source snapshot. It retains the Multica name and logo. The upstream project and its release channels are maintained separately.

[Advanced configuration](SELF_HOSTING_ADVANCED.md) · [Changes](MODIFIED-FILES.md)

## Run an isolated test instance

Use a fresh checkout, Node.js and Docker Compose. Review the [setup guide](SELF_HOSTING.md) before running these commands.

```sh
node scripts/local-check.mjs init
node scripts/local-check.mjs check
docker compose --env-file .env.lab -p multica-lab -f docker-compose.selfhost.yml up -d --build
```

Open [the local web app](http://127.0.0.1:3400) in a separate browser profile. Keep the environment file, logs, login codes and database volumes private. Use a fresh database. There is no migration from other community snapshots. Build from this checkout for the features below.

## Explore the tools

* **Analytics → Team** shows work visible to the signed-in member. Choose a date range and project, select a person or agent and inspect the report before export.
* **Runtimes → Local models** requires an operator to enable the [model manager](docs/local-models.md). Use a dedicated machine and trusted GGUF files.
* **Issue review → Checks** accepts a [browser plan](docs/browser-checks.md) on an isolated source installation. The standard image does not include Chromium.

## Try Issue review

Create a project, add two issues and open the first issue in the web app. Expand **Issue review** below the description. No agent connection is needed to try the manual controls.

| Tab | What to try |
| --- | --- |
| Checks | Add “Two projects with the same name get distinct URLs”. Record a failure and try closing the issue. Retest with evidence. Editing the issue scope or a linked pull request head invalidates the old decision. |
| Lessons | Propose a reusable rule with evidence. Have a workspace owner or admin (or the private project’s access manager) approve it, open the second issue and import it as a new criterion. Only approved rules from the same project appear as suggestions. |
| Research | Record two approaches in Quick mode or compare six rounds of three contributions in Full mode. Decide and have an independent reviewer check the proposal, then audit the comparison. |
| Pipeline | Pick three different agents for execution, review and repair. Confirm the run only when the issue, runtime and repository are ready for agent actions. |

Moving an issue to a different project **clears its review data**, including the research log, rules, criteria and automation state. Export anything needed first. Previous private chat turns remain in the original operator’s account. Never enter credentials in issue descriptions, reviews, evidence or prompts.

### Optional agent runs

Research automation starts only after explicit selection on a fresh brief. It uses separate chat sessions on private agents and runtimes owned by the operator. Full mode schedules 18 contributions across six rounds, six syntheses, a decision by a human or selected agent, then two review passes. Each investigator contributes once. Full automation requires 18 different investigators, a separate synthesis agent and an independent reviewer. A correction needs a fresh reviewer. The log supports pausing, resuming, limited retries and manual completion. A fresh chat cannot guarantee independent reasoning or prevent a locally configured tool from reading files. Use isolated, trusted runtimes. Agent runs can cost money.

The optional delivery pipeline is separate from native status workflows. It requests review of one linked pull request, requires a verdict with evidence for the current commit, allows one repair and checks the GitHub mirror. Pending or stale checks wait up to 30 minutes. A missing or ambiguous pull request, changed review target, incomplete acceptance or a workflow requiring a handoff leaves the issue for a person. A successful delivery can move an issue to Done. When browser checks are enabled, delivery also runs the staged preview for the reviewed commit. It never merges a pull request. Cancelling stops later stages. A task already issued can still finish.

Check results describe the mirrored commit only. They cannot verify local changes or guarantee the accuracy of an agent’s report. The integration tests simulate task results, GitHub snapshots and research responses. Real model sessions and production projects remain unverified.

## Source and distribution

The upstream web, desktop, mobile, server, daemon, CLI, project workflows and integrations are included. The new review panel targets the shared issue view. Use the web app for the walkthrough. Automated publishing workflows from upstream are inactive here. See [Contributing](CONTRIBUTING.md) and [the change list](MODIFIED-FILES.md).

Copyright 2025-2026 Index Labs (Hong Kong) Limited. Modified by Multica community fork contributors.

Retain the complete [Multica License](LICENSE), [NOTICE](NOTICE), branding and attribution. The [server EE](server/ee/LICENSE) and [client EE](packages/ee/LICENSE) terms accompany their respective directories. Source forks may be distributed under these terms. Hosting for third parties, even for free, or embedding Multica in a commercially distributed offering requires a commercial license from the producer. See the [upstream licensing guide](https://multica.ai/licensing).
