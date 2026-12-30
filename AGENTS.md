# Pokerbay

Read `brain/index.md` at the start of a session and consult notes relevant to the task.
Use the `brain` skill for durable project knowledge, corrections, and lessons.
Keep one topic per note and use wikilinks in indexes. Keep private data out of the vault.
After adding, moving, or removing notes, refresh the index from the repository root.

```sh
CLAUDE_PROJECT_DIR="$PWD" .claude/hooks/auto-index-brain.sh </dev/null
```

Noodle uses the local `todos.md` backlog. Keep the next ID unused and unique.
Run `noodle skills list` to check discovery and `adapters/backlog-sync` to inspect tasks.
Work in the assigned worktree and leave merges to the supervised loop.
