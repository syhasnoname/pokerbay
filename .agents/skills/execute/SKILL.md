---
name: execute
description: Implement, verify, and commit one assigned Pokerbay order in an isolated Git worktree.
schedule: "When an open backlog item is ready for implementation and its dependencies are satisfied."
---

# Execute a Pokerbay order

Read the stage prompt, any linked plan, project instructions and relevant notes from `brain/index.md`. Identify the expected result and how to check it. Keep changes within the assigned scope. Report unrelated findings separately.

## Worktree

Check `git worktree list`, `git branch --show-current` and `git status --short`. Reuse the worktree assigned by Noodle. If none was assigned, run `noodle worktree create <order-slug>` from the project root and use its reported path or `noodle worktree exec <order-slug> <command>`. Never implement or commit an order on main. Preserve existing edits.

## Verification

- Follow the repository's documented test, lint and build commands as they become available. Check the affected behavior directly and add a regression test for fixes when practical. Report any checks that could not run.
- For Noodle changes, run `noodle skills list`, `noodle schema orders` and `adapters/backlog-sync`. Check scripts with `for file in adapters/backlog-*; do sh -n "$file" || exit 1; done`. Use a temporary `NOODLE_TODOS_FILE` for adapter write tests.
- For vault changes, refresh the index as described in `AGENTS.md` and verify links. Inspect the diff and run `git diff --check` and `git diff --cached --check` before committing.

## Handoff

Stage only the intended files. Make one commit per logical change using `<type>(<scope>): <summary>`, with a short imperative summary. Report the commit, checks, and remaining limitations. Leave the worktree available for supervised approval. The loop handles merging. For an explicitly approved manual merge, run `noodle worktree merge <order-slug>` from the project root.
