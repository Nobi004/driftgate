# Releasing

The [Release Candidate workflow](../.github/workflows/release-build.yml) builds and
tests the program on five targets, then creates a **draft** release. Nobody but
the maintainers can see it until someone publishes it by hand.

## Rehearse

In GitHub, open **Actions > Release Candidate > Run workflow** and choose `main`.
This builds all five targets and assembles the release files as `v0.0.0-preview`.
It creates no draft. It does sign public build records, but for a branch, so they are
never accepted as a release.

A candidate builds the Apple-chip Mac archive on Linux and does not test it, because
GitHub sometimes has no free Mac of that kind. A final release must test it, and stops if it
cannot. A rehearsal tests it too, unless you select **Build the Apple-chip Mac archive
without testing it**. Rehearse with the test before you tag a final release.

## Check real models

The [Live checks workflow](../.github/workflows/live-checks.yml) sends at most two
short requests to each provider, without retries: a plain answer and an answer that
must follow a schema. It fails if a key appears in the output or the report. Ollama
and a small HTTP application run on GitHub's machine and need no key.

Once, add the keys as repository secrets. Each command asks for the value, so the key
is not stored in the shell history:

```bash
gh secret set ANTHROPIC_API_KEY
gh secret set GROQ_API_KEY
```

The OpenAI-compatible check uses Groq's OpenAI-compatible endpoint and `GROQ_API_KEY`
by default. To check another endpoint, add its key as `OPENAI_API_KEY` and enter its
address and model when you start the workflow. That key is then sent to that address.
Set a spending limit at each provider first.

Then open **Actions > Live checks > Run workflow** on `main`. Copy the `PASS` lines
into the table in the [release checklist](RELEASE_CHECKLIST.md#live-provider-verification).

## Release

1. Finish the open items in the [release checklist](RELEASE_CHECKLIST.md).
2. Make sure `docs/releases/vX.Y-release-notes.md` exists and is up to date. The
   draft copies it. Update `CHANGELOG.md` and the versions in `SECURITY.md` too.
3. Tag the commit on `main` and push the tag:

   ```bash
   git tag v0.4.0-rc.5
   git push origin v0.4.0-rc.5
   ```

4. Check the draft's files and notes, then publish it.

A tag must be `vX.Y.Z` or `vX.Y.Z-rc.N`. The workflow stops before building if the
name is wrong or the release notes are missing. Version tags cannot be moved or
deleted, so leave that tag and push a new one with a correct name or the next
number. A tag that ends in `-rc.N` becomes a prerelease.

A published release cannot be changed either. Check the draft carefully; to correct
a published release, make a new version.

## If one target fails

Hosted Mac runners are sometimes unavailable, and GitHub then cancels the job.
Run only that target again. The others keep their results, and the jobs that
depend on it run afterwards.

- In GitHub: when the run has finished, open it, point at the job and choose the
  re-run icon.
- With the GitHub CLI:

  ```bash
  gh run view RUN_ID --json jobs --jq '.jobs[] | "\(.databaseId) \(.name)"'
  gh run rerun --job JOB_ID
  ```

GitHub allows this for 30 days after the first run. It always uses the commit that
was tagged, so a code fix needs a new tag.

If the `draft` job says that a release already exists, look at that draft. Delete
it if you no longer need it, then run the `draft` job again.
