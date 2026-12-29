---
name: create-pr
description: Use when a pull request must be created or opened for a branch, or when the user says "make a PR", "open a PR", "push and create a PR" or "raise a PR", also as the last step of a different workflow such as finishing-a-development-branch. Also use when the user wants a PR description written or updated.
argument-hint: "[base-branch]"
---

# Create PR

Create each PR as a draft with a fixed description. The user reads the draft and moves it to Ready for Review. That step is always the user's, so do not run `gh pr ready`, also when a reviewer waits.

Arguments: `$ARGUMENTS`

## 1. Examine the branch

The base is the branch that the user gave. If there is none, use `dev`. Use `main` only if the current branch is `dev`, because only `dev` can go into `main`. Read the commits and the full diff, not only the commit messages:

```bash
gh pr list --head <branch> --state open --json number,url,isDraft
git fetch origin <base>
git status --short
git log --oneline origin/<base>..HEAD
git diff origin/<base>...HEAD
```

- If the current branch is the base, or there are no commits, tell the user and stop.
- If an open PR exists, give its URL. Change its description with `gh pr edit --body-file` only if the user asked for that.
- If there are uncommitted changes, continue, and name the files in your last message. They are not in the PR.

## 2. Get the check results

Run the formatter, linter and tests of the project, unless they ran on this commit in this session. If a check fails, show the failure and ask the user before you create the PR.

## 3. Write the description

Use these four sections, in this order, with these headings. They replace a PR template of the repository.

```markdown
## Brief Overview

<2-3 sentences for a reader who does not know the code: what the product or the team can do now, and why it is important. No file, function or library names.>

## Changes Overview

- **<area>**: <what changed>, because <why>.

## API Changes

| API | Route | Overview |
|---|---|---|
| <name> | `<METHOD> /<path>` | <New, Changed or Removed. One sentence.> |

## Test Plan

- **<check>**: `<command>` or <steps>. <Result>
```

- **Changes Overview:** one bullet for each logical change, not for each file. Give the technical details that a reviewer needs: behavior, data, limits, risks and known problems.
- **API Changes:** one row for each endpoint, RPC or event contract that a client can see. If there are none, keep the table with the one row `| - | - | No API changes |`.
- **Test Plan:** a bullet list with one bullet for each check, automated and manual. Include the checks that did not run. The result is one of these:
  - `Passed locally`: you saw it pass on this commit.
  - `Failed: <what failed>`
  - `Not run: <reason>`

## 4. Push and create the draft

The title is one short imperative sentence in the style of the repository history.

```bash
git push -u origin <branch>
gh pr create --draft --base <base> --head <branch> --title "<title>" --body-file - <<'EOF_BODY'
<description>
EOF_BODY
```

- If the push is rejected, stop and tell the user. Do not force it.
- If GitHub does not permit drafts in this repository, stop and tell the user. Do not create a PR that is not a draft.

## 5. Report

Give the PR URL, say that it is a draft, and list the checks that failed or did not run. The user moves it to Ready for Review.
