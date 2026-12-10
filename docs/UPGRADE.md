# Upgrading and rolling back

A release never costs you conversations, tasks or records. Each data directory carries a format, a newer release migrates it, and an older release that meets data it cannot read refuses by name and changes nothing.

## The formats

Each store has a format number in `.gusto-format` in its directory. A directory with data and no stamp is format 1. Every store is at format 1 in this release. Files inside the stores have their own versions ([FORMATS.md](FORMATS.md)); a reader refuses a version newer than it knows.

Every store but the last two is a folder of `GUSTO_DATA`, the current directory by default.

| Store | Directory | Holds |
| --- | --- | --- |
| tasks | `jobs` | each task's directory, with its signed record |
| sessions | `sessions` | agents, their threads and transcripts |
| setups | `setups` | skill sets |
| comparisons | `comparisons` | comparisons started from the pages |
| integrations | `integrations` | plugins an administrator imported, a folder for each version |
| presets | `presets` | what each person saved to start a chat again, a file each |
| crew | `crew` | the team's agents, which rooms add, a file each |
| changes | `changes` | the change record, `changes.jsonl` |
| tokens | the directory of `GUSTO_API_TOKENS` | API tokens |
| retention | `GUSTO_RETENTION` | the policy, the holds and the last sweep |

## Upgrade

Start the new release. Before it opens anything it checks every directory:

- One at an older format is migrated a step at a time, and stamped after each step. A failed step leaves the stamp, and the same start runs it again.
- One at a newer format than the release reads is refused, naming the directory, the format and the release that wrote it.
- One whose migration cannot be undone is refused until you allow it.

No directory is changed before all are checked, and the server does not start after a refusal. To see what a start would do:

```bash
gusto data check     # each store: nothing to do, or the steps and whether each can be undone
gusto data status    # each store's format and the release that wrote it
gusto version
```

`gusto data check` exits 1 when the server would refuse. Run it with the new binary before you replace the old one, so a refusal stops the upgrade while the running version keeps serving.

To allow a migration that cannot be undone, copy the directories first. Set `GUSTO_MIGRATE_IRREVERSIBLE=1` for that one start, then turn it off. After it runs, an older release cannot read that data, and going back means restoring the copy.

## Roll back

Stop the server, and every server that shares the data directory or the database, then keep the newer release installed, because only it can undo what it did:

```bash
gusto data rollback -to v0.1.0-rc.2
```

It refuses while a server holds the data directory or has a connection open to the database, and a server does not start while it runs. It checks every store and index first. If one has a migration that cannot be undone, it names it and changes nothing. Otherwise it takes the usage and task indexes back to the schema version that release reads, then each store back to the format that release wrote. Install that release and start it. Tasks and messages made under the newer release stay, in the older format.

The release v0.1.0-rc.2 wrote every store at format 1, so rolling back to it (`gusto data rollback -to <release>`) undoes nothing. A release that changes a format adds itself to `internal/datadir/releases.go`.

## Rehearse it on your data

```bash
deploy/rehearse-upgrade.sh ./gusto /var/lib/gusto v0.1.0-rc.2
```

It never changes the original. On a copy of your data directory it shows what the new binary would migrate, starts a server, loads each task's page, and runs `gusto verify` on every record. With a release named, it then rolls the copy back to that release's formats. It exits 1 and names the task when a page does not load or a record does not verify.

## Changing a format

A change that makes an old release misread what a new one wrote is a new format:

1. Raise the store's number in `internal/datadir/datadir.go`.
2. Add a `Step` in `internal/datadir/steps.go` from the old number, with `Up` (safe to run twice) and, if the change can be undone, `Down`.
3. Add the release to `Releases`.
4. Test the step on data the previous release made.

A test fails when a format has no step out of it, or when a release lists a format this one does not have.

## Changing an index's schema

The usage and task indexes are databases with numbered migrations in `internal/usage/migrations` and `internal/taskindex/migrations`. An older release refuses an index at a newer schema version, so:

1. Add `NNNN_name.sql` for each dialect, and `NNNN_name.down.sql` beside it to undo it. A migration with no down file cannot be rolled back past.
2. List the schema version each release reads under its `Indexes` in `internal/datadir/releases.go`.
3. Test that the index goes back to the previous release's version and keeps its rows.

`deploy/upgrade-check.sh` rolls back to the last two releases and starts them, so a migration that cannot be undone fails it.
