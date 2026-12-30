# Free Release Pilot

Owner: founder. Product: free, with optional feedback and no account requirement.

Ask five consenting developers to use the exact candidate archive. Use synthetic data and keep private contact details outside the repository. Do not collect keys or private model outputs.

1. Record candidate version, checksum, platform, and installation outcome.
2. Time the offline demo after installation. Ask which case regressed and why. Target: four of five explain it within five minutes.
3. Connect a real user endpoint/model, author at least five meaningful cases, and deliberately trigger one failure. Target: three external repositories activated.
4. Observe endpoint-to-first-failure time. Improvement target: four of five within fifteen minutes after installation.
5. Add a reviewed baseline and CI gate; confirm an intentional failure blocks the job.
6. Ask at least two activated repositories to repeat a meaningful run seven or more days later.
7. Record setup blockers, diagnosis errors, reasons to keep/remove the tool, and maintainer support time.

Send testers the [Try DriftGate guide](../TRY_IT.md). It covers steps 1 to 4 and asks for the
answers this table needs.

Use anonymous repository labels in committed aggregate results. Record unsuccessful attempts too. A demo does not count as real activation. There are no completed pilot observations yet.

| Anonymous pilot | Candidate/checksum | Platform | Demo time/result | Real endpoint cases | Deliberate failure | CI enabled | Repeat date/result | Blocker |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Pending | | | | | | | | |

Stable sign-off requires no unresolved serious onboarding defect and the thresholds in RELEASE_READY_IMPROVEMENT_PLAN.md. A later candidate that changes behavior must reverify the affected observations.
