# Changes to Multica

Modified by Multica community fork contributors. This source snapshot is built on [Multica](https://github.com/multica-ai/multica) at [1ff0390](https://github.com/multica-ai/multica/tree/1ff039024ad084dfeeccc0f2b68bd0fefef704e9). It includes changes to task workflows, review, research, deployment, tests, documentation and tooling. See [README](README.md), [LICENSE](LICENSE) and [NOTICE](NOTICE).

These notices cover the initial snapshot relative to that upstream revision. Paths are relative to the repository root. Line-ending differences are ignored.

## Modified data and checksum files

Each file here was modified by Multica community fork contributors. This notice accompanies each file whose format has no portable comment syntax.

- <code>packages/core/package.json</code>

## Other modified files

- <code>.dockerignore</code>
- <code>.env.example</code>
- <code>.github/RELEASING.md</code>
- <code>.gitignore</code>
- <code>CLI_INSTALL.md</code>
- <code>Dockerfile</code>
- <code>Dockerfile.collab</code>
- <code>Dockerfile.web</code>
- <code>Makefile</code>
- <code>README.md</code>
- <code>SELF_HOSTING.md</code>
- <code>SELF_HOSTING_ADVANCED.md</code>
- <code>apps/desktop/electron-builder.yml</code>
- <code>apps/desktop/electron.vite.config.ts</code>
- <code>apps/desktop/scripts/bundle-cli.mjs</code>
- <code>apps/desktop/src/main/cli-bootstrap.ts</code>
- <code>apps/desktop/src/main/daemon-manager-quit.test.ts</code>
- <code>apps/desktop/src/main/daemon-manager.ts</code>
- <code>apps/desktop/src/main/daemon-profile.test.ts</code>
- <code>apps/desktop/src/main/daemon-profile.ts</code>
- <code>apps/desktop/src/main/index.ts</code>
- <code>apps/desktop/src/main/main-app.ts</code>
- <code>apps/desktop/src/main/runtime-config-loader.test.ts</code>
- <code>apps/desktop/src/main/runtime-config-loader.ts</code>
- <code>apps/desktop/src/main/update-install-lifecycle.test.ts</code>
- <code>apps/desktop/src/main/updater.test.ts</code>
- <code>apps/desktop/src/main/updater.ts</code>
- <code>apps/desktop/src/renderer/src/App.tsx</code>
- <code>apps/desktop/src/renderer/src/components/daemon-localization.test.tsx</code>
- <code>apps/desktop/src/renderer/src/components/daemon-settings-tab.tsx</code>
- <code>apps/desktop/src/shared/runtime-config.ts</code>
- <code>apps/web/features/landing/components/download/all-platforms.tsx</code>
- <code>apps/web/features/landing/components/download/cli-section.test.tsx</code>
- <code>apps/web/features/landing/components/download/cli-section.tsx</code>
- <code>apps/web/features/landing/components/download/hero.tsx</code>
- <code>apps/web/features/landing/site/cli-page.tsx</code>
- <code>apps/web/features/landing/site/demo/cli-visuals.tsx</code>
- <code>apps/web/features/landing/utils/github-release.test.ts</code>
- <code>apps/web/features/landing/utils/github-release.ts</code>
- <code>docker-compose.selfhost.build.yml</code>
- <code>docker-compose.selfhost.yml</code>
- <code>packages/core/api/client.ts</code>
- <code>packages/core/runtimes/commands.test.ts</code>
- <code>packages/core/runtimes/commands.ts</code>
- <code>packages/views/common/cli-install-command.test.tsx</code>
- <code>packages/views/common/cli-install-command.tsx</code>
- <code>packages/views/issues/components/issue-detail.tsx</code>
- <code>packages/views/onboarding/steps/cli-install-instructions.test.tsx</code>
- <code>packages/views/runtimes/components/connect-remote-dialog.test.tsx</code>
- <code>packages/views/runtimes/components/connect-remote-dialog.tsx</code>
- <code>packages/views/runtimes/components/update-section.test.tsx</code>
- <code>packages/views/runtimes/components/update-section.tsx</code>
- <code>scripts/install.ps1</code>
- <code>scripts/install.ps1.test.ps1</code>
- <code>scripts/install.sh</code>
- <code>scripts/install.test.sh</code>
- <code>scripts/selfhost-config.test.sh</code>
- <code>scripts/selfhost-wait.sh</code>
- <code>scripts/selfhost-wait.test.sh</code>
- <code>server/cmd/multica/cmd_update.go</code>
- <code>server/cmd/multica/cmd_update_test.go</code>
- <code>server/cmd/server/main.go</code>
- <code>server/cmd/server/router.go</code>
- <code>server/internal/cli/update.go</code>
- <code>server/internal/cli/update_source_test.go</code>
- <code>server/internal/handler/daemon.go</code>
- <code>server/internal/handler/issue.go</code>

## Added files

- <code>.github/workflows/ci.yml.disabled</code>
- <code>.github/workflows/composio-spec-drift.yml.disabled</code>
- <code>.github/workflows/desktop-smoke.yml.disabled</code>
- <code>.github/workflows/migration-numbers.yml.disabled</code>
- <code>.github/workflows/mobile-verify.yml.disabled</code>
- <code>.github/workflows/openclaw-config-smoke.yml.disabled</code>
- <code>.github/workflows/promote-release.yml.disabled</code>
- <code>.github/workflows/release.yml.disabled</code>
- <code>.github/workflows/ui-performance.yml.disabled</code>
- <code>MODIFIED-FILES.md</code>
- <code>apps/desktop/src/main/cli-bootstrap.test.ts</code>
- <code>docs/issue-review.uk.md</code>
- <code>e2e/issue-workflows.spec.ts</code>
- <code>packages/core/constants/release.ts</code>
- <code>packages/core/issue-pipeline/index.ts</code>
- <code>packages/core/issue-pipeline/studio.test.ts</code>
- <code>packages/core/issue-pipeline/studio.ts</code>
- <code>packages/core/issue-pipeline/use-studio.ts</code>
- <code>packages/views/issues/components/issue-studio.test.tsx</code>
- <code>packages/views/issues/components/issue-studio.tsx</code>
- <code>packages/views/issues/components/pipeline-panel.tsx</code>
- <code>packages/views/issues/components/research-flow.tsx</code>
- <code>packages/views/issues/components/research-studio.test.tsx</code>
- <code>packages/views/issues/components/research-studio.tsx</code>
- <code>packages/views/issues/components/studio-agents.tsx</code>
- <code>scripts/local-check.mjs</code>
- <code>scripts/local-check.test.mjs</code>
- <code>server/internal/handler/issue_delivery.go</code>
- <code>server/internal/handler/issue_delivery_test.go</code>
- <code>server/internal/handler/issue_studio.go</code>
- <code>server/internal/handler/study_flow.go</code>
- <code>server/internal/handler/study_flow_queue.go</code>
- <code>server/internal/handler/study_flow_test.go</code>
- <code>server/internal/qualityci/gate.go</code>
- <code>server/internal/qualityci/read.go</code>
- <code>server/internal/qualityci/read_test.go</code>
- <code>server/internal/qualityci/report.go</code>
- <code>server/internal/qualityci/report_test.go</code>
- <code>server/internal/researchbrief/prompt.go</code>
- <code>server/internal/researchbrief/state.go</code>
- <code>server/internal/researchbrief/state_test.go</code>
- <code>server/internal/service/studio_task.go</code>
- <code>server/internal/studio/delivery.go</code>
- <code>server/internal/studio/library.go</code>
- <code>server/internal/studio/ready.go</code>
- <code>server/internal/studio/review.go</code>
- <code>server/internal/studio/state.go</code>
- <code>server/internal/studyflow/answer.go</code>
- <code>server/internal/studyflow/flow.go</code>
- <code>server/internal/studyflow/flow_test.go</code>
- <code>server/migrations/1058_issue_studio.down.sql</code>
- <code>server/migrations/1058_issue_studio.up.sql</code>
- <code>server/migrations/1059_issue_studio_identity.down.sql</code>
- <code>server/migrations/1059_issue_studio_identity.up.sql</code>
- <code>server/migrations/1060_issue_studio_library.down.sql</code>
- <code>server/migrations/1060_issue_studio_library.up.sql</code>
- <code>server/migrations/1061_issue_studio_active.down.sql</code>
- <code>server/migrations/1061_issue_studio_active.up.sql</code>
- <code>server/migrations/1062_issue_studio_active_studies.down.sql</code>
- <code>server/migrations/1062_issue_studio_active_studies.up.sql</code>
- <code>server/migrations/1063_studio_project_boundary.down.sql</code>
- <code>server/migrations/1063_studio_project_boundary.up.sql</code>

## Upstream workflow templates stored with a .disabled suffix

- <code>.github/workflows/ci.yml</code>
- <code>.github/workflows/composio-spec-drift.yml</code>
- <code>.github/workflows/desktop-smoke.yml</code>
- <code>.github/workflows/migration-numbers.yml</code>
- <code>.github/workflows/mobile-verify.yml</code>
- <code>.github/workflows/openclaw-config-smoke.yml</code>
- <code>.github/workflows/promote-release.yml</code>
- <code>.github/workflows/release.yml</code>
- <code>.github/workflows/ui-performance.yml</code>
