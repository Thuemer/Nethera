## 1. Scope and preparation
- [x] 1.1 Create a purpose-named branch and record existing dirty files separately.
- [x] 1.2 Read MetaSpec and existing frontend patterns; document scope and verification boundaries.

## 2. Implementation
- [x] 2.1 Simplify visual framing, routine feedback, form spacing and configuration summary without a redesign.
- [x] 2.2 Remove duplicate assignment text and show row-level draft labels only for local changes.
- [x] 2.3 Correct neutral unknown router states and missing device counts.
- [x] 2.4 Keep traffic columns readable on narrow screens and label download/upload chart series.

## 3. Verification
- [x] 3.1 Add regression coverage for missing data, local changes and presentation layout.
- [x] 3.2 Run JavaScript and browser suites; inspect desktop/mobile screenshots and all protection tabs.
- [x] 3.3 Record evidence and excluded-scope checks; provide local preview and manual presentation checklist.
- [ ] 3.4 Validate change with OpenSpec CLI when available.
- [x] 3.5 Remove repeated demo explanations, retain one source label and error feedback, and test demo/live transitions without writes.

## 4. Consistency follow-up (29.11.2026, local only)
- [x] 4.1 Fetch team branches; isolate work on `fix/frontend-consistency` from clean release `796f5e2`.
- [x] 4.2 Inspect baseline desktop/mobile screenshots and replace ambiguous online toggles with explicit all/online choices, preserving filtering and router contracts.
- [x] 4.3 Align control sizing, native select affordances and configuration layout without changing business logic.
- [x] 4.4 Verify all five feature contracts, responsive layouts, keyboard/filter states and screenshots. After user clarification, restore all other topology styling; keep only the explicit all/online selector.
- [x] 4.5 Update existing documentation and provide an isolated local preview. No commit, push or deployment before review.

## 5. Approved frontend-only release (29.11.2026)
- [x] 5.1 Refresh remote branches and inspect the running cloud image; obtain frontend-only build/deployment approval.
- [ ] 5.2 Include reviewed styles in the compatible release and verify unchanged backend, login, website and feature contracts.
- [ ] 5.3 Commit and push `fix/frontend-consistency` after another remote check, without force-push.
- [ ] 5.4 Preserve rollback metadata, build/test the exact image and update only the frontend image with preconditions.
- [ ] 5.5 Verify deployed hashes/digest and protected resources; update release documentation and push metadata safely.
