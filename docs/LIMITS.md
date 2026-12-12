# Limits on what one person or team runs at once

`GUSTO_TASK_CONCURRENCY` sets how many tasks the server runs at once. Two settings stop one person or team from taking all of them.

| Setting | Meaning | Chart |
| --- | --- | --- |
| `GUSTO_LIMIT_PERSON` | the most tasks one person runs at once | `jobs.limitPerson` |
| `GUSTO_LIMIT_TEAM` | the most tasks one team runs at once | `jobs.limitTeam` |

Zero or unset is no limit. Compose takes the two variables in `.env`.

A person is the signed-in address, the shared sign-in (one person), or `token:<name>` for a task an API token sent. A team is the team the task is in, which is also what spending groups by. Every task is in a team, the first one, `main`, unless it names another.

A limit is a hard cap. With two runners and a person limit of one, a second runner stays idle when nobody else waits. Set the person limit to the share of runners one person should hold. Leave it unset on a server with one user.

Comparisons start one task per agent. A person limit of one makes a comparison run its agents one after another.

## A task over its limit

The task stays queued while something holds it. Its page shows one reason, checked in this order: its agent is busy, the person limit, the team limit, the organization's quota, every runner busy. When a running task ends, the queue starts the earliest queued tasks that nothing holds; a raised limit is seen within five seconds. Tasks start in the order they arrived, with two exceptions: Steer, or Send now on a queued message, puts a message before the others waiting in its own conversation; and a crash part way through a Steer can send the messages it was moving to the end of the line.

The task's page and its Activity line say what holds it, and where it stands in the queue. The Activity page's *waiting* filter is the queue.

| Message | Cause |
| --- | --- |
| Amy already has 1 running, the most one person may run at once | the person limit |
| The team platform already has 2 running, the most a team may run at once | the team limit |
| This organization may run 1 at a time and has 1 running | the organization's quota ([below](#a-quota-for-the-whole-server)) |
| Every runner is busy: 2 of 2 | every worker is on a task |
| Starting now | nothing holds it, and a worker is about to take it |
| Waiting for this agent to finish its last message | a turn of the same conversation is running |
| Waiting for this agent to finish a reply in another conversation | the agent is replying in another of its conversations: one agent writes one reply at a time across them |
| Waiting for this agent to finish a task | a task given to the agent's instance is running |
| Waiting for this agent to finish a reply in a conversation | for a task given to an instance: a turn of one of its conversations is running |
| Waiting for Ada to finish the message before this one (on the room's page) | a turn of the same agent in the same conversation of a room is running. The room's other agents run beside it ([ROOM-WORK.md](ROOM-WORK.md)) |
| Waiting for Ada to finish a reply in another conversation (on the room's page) | the same agent is replying in another conversation of the room |

## A quota for the whole server

A hosted organization's server runs under a quota that its gusto cloud writes ([CLOUD.md](CLOUD.md)). `GUSTO_QUOTA` names the file:

```json
{"jobs": 3, "concurrent": 1, "note": "Confirm the admin's email address to raise this limit."}
```

| Field | Meaning |
| --- | --- |
| `jobs` | how many tasks may start in all, or in a calendar month (UTC) when `monthly` is true |
| `concurrent` | how many may run at once, whoever asked |
| `note` | a sentence added to the refusal, saying how to lift the limit |

Zero is none.

- A task past `jobs` is refused when asked for. The pages show the reason and the API answers 429.
- A task past `concurrent` stays queued and says "This organization may run 1 at a time and has 1 running".
- The server rereads the file each second. A lifted limit applies to the next task without a restart.
- A server started with `GUSTO_QUOTA` and an unreadable file does not start.
- A server that loses the file while running refuses every new task and runs one at a time. It does not fall back to no limit.
