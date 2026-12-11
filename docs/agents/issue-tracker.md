# Issue tracker: GitHub

Issues and specs for this repo live as GitHub issues. Use the `gh` CLI for all operations.

## Conventions

- **Create an issue**: `gh issue create --title "..." --body "..."`. Use a heredoc for multi-line bodies.
- **Read an issue**: `gh issue view <number> --json number,title,body,labels,comments`.
- **List issues**: `gh issue list --state open --json number,title,body,labels,comments --jq '[.[] | {number, title, body, labels: [.labels[].name], comments: [.comments[].body]}]'` with appropriate `--label` and `--state` filters.
- **Make an issue a sub-issue of a parent**: `gh issue create --parent <parent> ...`, or `gh issue edit <parent> --add-sub-issue <child>` afterwards (`gh` 2.94+). Older `gh`: `gh api --method POST repos/<owner>/<repo>/issues/<parent>/sub_issues -F sub_issue_id=<child-db-id>` (database id, as in **Blocking** below). Without sub-issues, put `Part of #<parent>` at the top of the child body.
- **Blocking**: GitHub's **native issue dependencies**, the canonical, UI-visible representation. Add an edge with `gh issue create --blocked-by <n>,<n> ...` or `gh issue edit <child> --add-blocked-by <blocker>` (`gh` 2.94+). Older `gh`: `gh api --method POST repos/<owner>/<repo>/issues/<child>/dependencies/blocked_by -F issue_id=<blocker-db-id>`, where `<blocker-db-id>` is the blocker's numeric **database id** (`gh api repos/<owner>/<repo>/issues/<n> --jq .id`, _not_ the `#number` or `node_id`). Where dependencies aren't available, fall back to a `Blocked by: #<n>, #<n>` line at the top of the child body. A ticket is unblocked when every blocker is closed or has landed (see **Close through a PR**); **Unblock** lifts a landed blocker's edge.
- **Count open blockers**: `gh api repos/<owner>/<repo>/issues/<n> --jq .issue_dependencies_summary.blocked_by` (open blockers only; 0 means startable). `gh issue view <n> --json blockedBy` also lists closed blockers, so filter it: `--jq '[.blockedBy.nodes[] | select(.state == "OPEN")] | length'`.
- **Comment on an issue**: `gh issue comment <number> --body "..."`
- **Apply / remove labels**: `gh issue edit <number> --add-label "..."` / `--remove-label "..."`
- **Close through a PR**: a ticket that ships code closes when the pull request carrying it merges, never by hand. Give the commit that completes it a `Closes #<n>` footer, and one that only partly covers it `Refs: #<n>`; the PR body lists every completed ticket with `Closes #<n>`. Once its work lands on the current branch, the ticket counts as done for blocking; `git log -1 --format=%h --grep='^Closes #<n>$'` prints the commit that landed it.
- **Unblock**: once a blocker lands, lift its edge off a dependent so the dependent stops showing as Blocked before the PR merges. First comment on the dependent, naming the blocker and the branch it landed on but no commit SHA, since `gresign` rewrites every SHA before the push: `gh issue comment <dependent> --body "Unblocked: #<blocker> landed on <branch> and closes when that branch's PR merges."`. Then `gh issue edit <dependent> --remove-blocked-by <blocker>` (`gh` 2.94+). Older `gh`: `gh api --method DELETE repos/<owner>/<repo>/issues/<dependent>/dependencies/blocked_by/<blocker-db-id>` (database id, as in **Blocking** above).
- **Close**: only for a ticket that ships no code, such as a research ticket that unblocks others. Post the explanation with `gh issue comment <number> --body "..."`, then `gh issue close <number>`. On an already-closed issue, `gh issue close --comment` drops the comment and still exits 0.

Infer the repo from `git remote -v`; `gh` does this automatically when run inside a clone.

GitHub shares one number space across issues and PRs, so a bare `#42` may be either: resolve with `gh pr view 42` and fall back to `gh issue view 42`.

## When a skill says "publish to the issue tracker"

Create a GitHub issue.

## When a skill says "fetch the relevant ticket"

Read it as in **Read an issue** above.

## Wayfinding operations

Used by `/wayfinder`. The **map** is a single issue with **child** issues as tickets.

- **Map**: a single issue labelled `wayfinder:map`, holding the Notes / Decisions-so-far / Fog body. `gh issue create --label wayfinder:map`.
- **Child ticket**: an issue linked to the map as a GitHub sub-issue (see **Make an issue a sub-issue of a parent**). Where sub-issues aren't enabled, add the child to a task list in the map body and put `Part of #<map>` at the top of the child body. Labels: `wayfinder:<type>` (`research`/`prototype`/`grilling`/`task`). Once claimed, the ticket is assigned to the driving dev.
- **Blocking**: see **Blocking** under Conventions.
- **Frontier query**: list the map's open sub-issues that have no assignee and are unblocked (see **Blocking**), in map order; the first wins. `gh api --paginate repos/{owner}/{repo}/issues/<map>/sub_issues --jq '.[] | select(.state == "open" and (.assignees | length) == 0) | "#\(.number) \(.title) (open blockers: \(.issue_dependencies_summary.blocked_by))"'` lists the candidates; for one with open blockers, `gh issue view <n> --json blockedBy --jq '.blockedBy.nodes[] | select(.state == "OPEN") | .number'` names them, and each must have landed. Without sub-issues, read the children from the map's task list instead, and drop any with an assignee or an open, unlanded issue in its `Blocked by` line.
- **Claim**: `gh issue edit <n> --add-assignee @me`, the session's first write.
- **Resolve**: `gh issue comment <n> --body "<answer>"`, then close it as in **Close through a PR** or **Close** above, then append a context pointer (gist + link) to the map's Decisions-so-far.
