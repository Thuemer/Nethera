## Why

Best of Projects needs a consistent, readable frontend without another redesign. Repeated notices, nested row panels and ambiguous unknown states make routine workflows harder to scan. This change implements the usability and error-state requirements in `Documentation/meta-spec.md`, sections 13 and 14.

## What Changes

- Keep Nethera colors, navigation, page structure and existing functionality.
- Reduce repeated visual framing and information in protection, time limits, configuration and status.
- Distinguish missing telemetry from zero devices or a confirmed offline router.
- Add repeatable browser checks, screenshots and a presentation checklist.

## Capabilities

### New Capabilities
- `frontend-presentation-quality`: readable, responsive existing workflows with truthful status feedback.

### Modified Capabilities
- None. No API or router capability changes.

## Impact

Branch: `fix/frontend-presentation-polish`. Local review only; no commit, push or deployment in this change's implementation phase.

Scope: application presentation, focused frontend status logic, tests and documentation. Topology is owned by Manu and excluded, including its shared data contracts. Website, authentication, backend, router, accounts, database and deployment resources remain unchanged.

The working tree already contains the previous frontend rollout's changes in `index.html`, two topology files, the presentation checklist, two deployment files and `tests/presentation-browser.cjs`. Preserve these separately; do not treat them as new polish work or stage them implicitly.

## Follow-up scope: 29 November 2026

The current local follow-up uses the clean release `796f5e2` on `fix/frontend-consistency`. Team refs were fetched; `origin/main=1f48193` is already included. No merge or replacement of team changes was needed.

Only presentation and UI selection controls are in scope. The user explicitly retained the new `Alle Geraete / Nur online` selector, but restricted all other topology work to margins/paddings. Existing graph layouts, colors, rendering, data and other buttons remain unchanged. The same explicit selection is used in protection. Configuration gets balanced columns, native select indicators and clearer confirmation layout. All five existing feature contracts remain unchanged. No commit, push or deployment before local review.
