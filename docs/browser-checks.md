# Browser checks for issue review

A human with issue access can require Chromium evidence alongside the acceptance criteria. The server runs a local static build at 1366 × 820 and 390 × 844. It checks real interactions, visible elements, JavaScript and console errors, horizontal overflow, optional layout and text constraints, reference images and motion. The worker never accepts a verdict from an agent or a browser client.

## Configure an isolated source installation

Use a non-root service account with Node 22, Chromium and the repository's pinned Playwright dependencies. In the repository root run `pnpm install --frozen-lockfile`, then `pnpm exec playwright install chromium`. Install the OS libraries required by Chromium. Keep Chromium sandboxing enabled on Linux. Apply server migrations, including 1076. The standard self-host server image does not ship a browser or Node. Use a source installation for this optional worker.

Set these variables for the server process, then restart it.

| Variable | Value |
| --- | --- |
| `MULTICA_BROWSER_RUNNER` | Absolute path to this checkout's `scripts/check-interface.mjs` |
| `MULTICA_BROWSER_PLANS` | Absolute path to a separate directory of read-only test builds |
| `PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH` | Optional absolute path to a compatible Chromium binary |

Every server instance sharing a database needs the same plans and configuration. Put the files below in `<plans>/<workspace UUID>/<issue UUID>/`. The workspace and issue API responses contain both identifiers. Use immutable, operator-reviewed directories and replace a full build atomically. Use a dedicated test host with outbound traffic denied. Do not mount credentials or writable project checkouts. A browser running JavaScript is not a security boundary for hostile code.

* `site/index.html` and its static assets make up the preview. Keep files under 8 MiB each. Use relative resources. The runner resolves requests from an intercepted preview origin. Live APIs, external fonts, remote scripts, popups, WebSockets and service workers are unsupported. Use synthetic data.
* `plan.json` contains the steps. Do not put credentials in the plan or preview. Images and measurements are visible to eligible human members with access to the issue.
* Optional `1366.png` and `390.png` are reviewed full-viewport references at device scale 1, captured after the steps and before the motion trigger. Use the same fonts, browser version, locale and operating system. Never approve a new baseline automatically.

## Sample plan

```json
{
  "steps": [
    { "type": "fill", "selector": "#name", "value": "Preview" },
    { "type": "click", "selector": "#apply" },
    { "type": "expect", "selector": "h1", "text": "Preview", "minFont": 24, "contrast": 4.5 },
    { "type": "expect", "selector": "#toggle", "minHeight": 44, "noClip": true, "separateFrom": "h1" }
  ],
  "motion": {
    "trigger": "#toggle", "target": "#drawer",
    "property": "opacity", "final": "1",
    "minMs": 150, "windowMs": 850, "reduced": true
  }
}
```

* For a linked pull request, add `"head"` with its exact full commit ID. An unlinked issue uses no head. Multiple or unknown heads cannot be accepted. The operator is responsible for matching the staged files to the declared commit. The runner does not check out code or attest to build provenance.
* Use 1–30 steps with unambiguous CSS selectors. At least one visible `expect` is required. `hover` and `press` with a keyboard `value` are also supported. Text matches a substring. A target must fit horizontally. Dimensions support `minWidth`, `minHeight` and `minFont` in CSS pixels. Contrast measures opaque sRGB text on a solid background. Use other accessibility tools for images, gradients, overlays or a full audit.
* To compare pixels, add `"baseline": 0.005` at the top level. Both PNGs are required. This permits 0.5% changed pixels. A channel delta over 8 counts as a change. The maximum permitted threshold is 0.1. Omit the field to skip pixel comparison.
* Omit `motion` for static screens. A motion test clicks a trigger, samples a visible target's computed property on animation frames over 300–4000 ms and checks for at least three distinct states, a matching final CSS serialization and at least 60 ms of stability. Include settling time in the window. Set `reduced` to true to rerun with reduced motion and require the same final state in at most one change. The three previews illustrate timing. Frame measurements determine the result. They do not measure performance on physical devices.

## Run and inspect

1. Open **Issue review → Checks → Require & run checks**. Refresh the panel after adding a plan. The currently staged preview is now required before Done. Review the two viewport cards. Select a thumbnail to download the compressed image.
2. Fix failures and select **Run again**. A new run replaces prior evidence. Changing the issue scope or a linked commit invalidates previous results. Replacing staged files alone does not invalidate saved results. Run again after changing a plan or build.
3. **Cancel checks** discards late results. An already launched browser can finish within its timeout. **Remove requirement** asks for confirmation before removing the gate and evidence. Moving the issue across projects clears the entire review. Keep private backups if needed.
4. Starting or repairing an automated delivery resets the configured browser checks. The pipeline queues a fresh run after review and passing CI. It waits for the current revision, then requires all manual criteria as well. A missing plan, failed run or revision mismatch leaves review with a person. Checks cannot be disabled during active delivery.

Each server processes one run at a time. Runs have a 90-second limit. Interrupted claims fail after two minutes. To reproduce the runner tests locally use `node --test scripts/check-interface.test.mjs`. For a private diagnostic run use `node scripts/check-interface.mjs <issue-directory> [commit]`. Its JSON contains screenshots. Keep that output out of source control.

## End-to-end tests

Point the E2E test process and the test API at the same disposable database and the same absolute runner and plans paths. Run `pnpm exec playwright test e2e/browser-review.spec.ts` with the normal E2E harness. The test creates a new plan for its issue only, checks both viewports and verifies that changing the title blocks completion.
