# Driftgate Completion Continuation Plan

Date: 2026-09-27

This pass continues the launch-readiness work after DG-01 through DG-11 scaffolding. It focuses on closing correctness gaps that could otherwise surprise users in CI.

## Implemented In This Pass

- Add `prompt_file` support for test prompts stored beside the suite.
- Add explicit run policy:
  - `policy.min_case_pass_rate`
  - `policy.max_regressed_cases`
- Serialize policy into run artifacts.
- Apply `min_case_pass_rate` when recalculating case status.
- Allow prompt changes during baseline comparison while reporting `prompt_changed`.
- Honor allowed pass-rate regressions from the accepted baseline policy.

## Remaining External Gates

These still require external systems or user action:

- Run the GitHub Actions matrix on Linux, Windows, and macOS.
- Run Linux race tests in CI.
- Verify advertised live provider/model combinations using real keys or local models.
- Complete pilot/onboarding observations from the release checklist.
