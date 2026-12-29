# Security policy

## Report a problem

Please report security problems privately:
[open a private report](https://github.com/Nobi004/driftgate/security/advisories/new).
Do not open a public issue.

Include the version (`driftgate version`), what an attacker could do, and the
smallest suite or command that shows it. Remove API keys, `.env` files and private
prompts first.

One person maintains DriftGate. You will get an answer in the private report, and
credit in the advisory if you want it.

## Supported versions

Until v1.0, only the newest release gets security fixes.

| Version | Security fixes |
| --- | --- |
| v0.4.x, including v0.4.0-rc.3 | Yes, in the next version |
| v0.3.0-rc.1 and earlier | No; move to v0.4.0-rc.3 or later |

v0.4.0 fixes security problems that earlier versions have. See its
[release notes](docs/releases/v0.4-release-notes.md).

## Check a download

From v0.4.0-rc.3 on, GitHub signs a record of where each archive was built. The GitHub
Action checks it before it runs the program. To check it yourself, see
[Release archives](README.md#release-archives).

## What counts

For example:

- a suite, baseline or model response that makes DriftGate leak a secret, or write
  outside the paths it was given
- a failing check that DriftGate reports as passed
- a way to make the GitHub Action install or run a changed program

These are not security problems in DriftGate:

- a model that gives a wrong or unsafe answer
- a person who may change the workflow, suite or accepted baseline and weakens the
  gate; review those files like code
