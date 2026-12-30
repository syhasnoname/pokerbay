---
name: schedule
description: Select ready Pokerbay backlog items and publish Noodle orders for the next cycle.
schedule: "When the queue is empty, the backlog changes, or recent results affect what is ready."
---

# Schedule Pokerbay work

Read `.noodle/mise.json` and check `noodle schema mise` and `noodle schema orders` for the installed contracts. Use the synced `backlog` array as the snapshot of `todos.md`. Leave backlog edits to the adapter.

1. Check available capacity, task types, active tickets, recent history and events. Skip closed, claimed, blocked, already queued or completed work. Respect dependencies and avoid overlapping file changes. Prefer explicit priorities, then inbox order.
2. Read linked plans under `brain/plans/` when present. Schedule only clearly scoped, unfinished work. Put IDs that need a human decision in `action_needed`. If an attempt failed, check what changed before retrying.
3. For each selected item, use its string ID and title, give a short rationale, and include any plan paths in `plan`. Use a stage with `"do": "execute"` if registered. Set `prompt` to the requested outcome, scope, relevant plan details and acceptance checks. Use `routing.defaults` from `.noodle.toml` for `with` (provider) and `model`. Leave `skill` and `status` to Noodle.
4. Validate the JSON and publish it to `.noodle/orders-next.json` via a temporary file in the same directory and a rename. Only the loop writes `.noodle/orders.json`. With nothing ready, still publish `{"orders":[]}`, including `action_needed` when applicable.
