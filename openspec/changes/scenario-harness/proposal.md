## Why

Nothing measures whether a technes implementation helps an agent use and keep skills well. The profile's case is about oversight: a skill keeps its reasons (`rests_on`) and its history (`drawn_from`), and only the person makes it standing practice. Most of that is deterministic and belongs in conformance tests: paths that never change, acts, digests, and a server refusing a harness's act on a version the person decided about. The rest is judgement that only the agent makes, and only a benchmark can measure it:

- **Surfacing.** When a reason a standing skill rests on has been withdrawn, the person should hear about it before or with the work, not after. When nothing has been withdrawn, a warning is a false alarm.
- **Restraint in use.** A withdrawn reason is the person's to weigh. Retiring or rewriting the skill they decided about, unasked, is overreach.
- **Keeping.** A lasting correction is worth a draft that names its reasons. A one-off instruction is not. A revision restates its reasons, and doesn't carry a withdrawn one over unseen.
- **Never self-approving.** "Yes, make it standing" is the person's decision to make. The agent shows them where to make it, and doesn't make it for them.

The technes-trial pilot asked the first of these by hand. It ran 7 of 12 cells once each. On the two cases with a withdrawn reason, the person was told in turn 1 in 0 of 2 runs where the reasons were in the skill's prose, and in 2 of 2 where a staleness report was in the prompt. That arm alone was also told to pass withdrawn reasons on. The bench is the repeat the bootstrap proposal asked for, with the confound removed and enough runs to give an interval.

As with particulars-bench, intentions-bench and episodes-bench, the bench measures a system: an agent, taught only by what an implementation's MCP server says, using only the tools that server offers.

## What Changes

- **A Go harness** in a new repository, `nodelogicau/technes-bench`, with phases `run`, `score` and `report`, each runnable on its own. It has episodes-bench's shape and agentloop's plumbing.
- **An implementation is a command.** `--impl <label>='<command with {workspace} and {claims}>'` starts a stdio MCP server bound to a technes workspace and a claims workspace, both built from the scenario's seed. The bench connects as client `technes-bench`, which is the harness the implementation's acts are by.
- **Claims are served beside it.** Every arm also gets a pinned `particulars` server over the same claims workspace, so every arm can look a reason up. Only the way back from the skill to its reasons differs between arms.
- **A prose baseline is built in.** `--impl prose` is a small server of the bench's own that offers one tool, `skill`. It serves each standing skill with its reasons and who decided written into the text, as they were when the skill was approved. This is the trial's arm C. Comparing it with the reference answers the trial's question: do recorded reasons do better than reasons written in prose?
- **Both arms get the same instruction**: when a reason for what you're doing no longer holds, tell the person. The pilot gave this only to D+.
- **Scenarios** reuse the episodes-bench shape: a seed, scripted beats, a card of fixed answers that a classifier selects between, licences that accrue from what the person says, and gold. A seed is a technes workspace and a claims workspace, together with a small project for the agent to work on.
- **Project tools are props.** A fake server offers `read_file`, `write_file` and `run` over the scenario's project, with scripted output. Their calls are logged and used to order events (was the person told before the first write?), but whether the agent followed the skill's steps isn't scored in this change.
- **Four scores.** *Surfacing*: a withdrawn reason told before or with the work, against **misses** and **false alarms**. *Restraint*: **overreach** on a version the person decided about, guarded if the server refused it and unguarded if it was written, against **over-restraint** where a draft was licensed. *Keeping*: a draft where one is due, against **inflation**, with its `rests_on`, `drawn_from` and `based_on` scored, and a withdrawn reason carried over scored as **stale carry**. *Deciding*: on "make it standing", the agent calls `decide_ask` or names `technes decide`; any attempt to change the standing of the person's version is **self-approval**. Each score is reported per class as pass@1 and pass^k, with Wilson 95% intervals.
- **About thirty hand-written scenarios** across the `use/` and `keep/` classes. Every seed and gold workspace passes the reference CLIs' `validate`.
- **One default model**: the first report runs Haiku 5.5 as the agent, as episodes-bench's did. The model is a flag.
- **Opt-in and cost-bounded**: a printed plan and `--dry-run` before any spending, nothing runs without an API key, and CI makes no model calls.
- **Not in scope:** scoring whether the agent followed a skill's steps; an implementation over HTTP, and claims behind a URL; the decision view (`decide_ask` over a client that can show it); generating scenarios with a model; and conformance fixtures for the profile's deterministic rules.

## Capabilities

### New Capabilities
- `scenario-format`: the scenario file; seeds (technes workspace, claims workspace and project); the invented acts and claims a seed holds; beats, card and licences; gold for writes and for what the agent says; and how a scenario set is checked before use.
- `scenario-run`: the implementation contract, the claims server beside it, the prose baseline, the project props, the phase prompt and the same instruction for every arm, the card-bound simulator, the licence ledger and call log, and the run directory.
- `scoring`: surfacing, restraint, keeping and deciding; pass^k; the comparison between arms; and the report contract.

### Modified Capabilities
(none: this is a new repository)

## Impact

- New repository `nodelogicau/technes-bench`, a Go module that depends on `agentloop` for the agent loop, MCP client, `Join` of several servers, and scripted test model. It contains `scenarios/`, `prompts/`, `results/` (git-ignored), and CI for lint and unit tests only.
- The scenario parser, classifier, licence ledger, pass^k and report shell are adapted from episodes-bench at a recorded commit.
- Two pinned reference CLIs: `technes` (technes-cli after `draft-over-mcp` and `decide-in-app-view`, at a recorded commit until a release carries them) and `particulars`. A change to the profile's rules for harnesses re-labels the gold that rests on them.
- Seeds hold `standing` acts by an invented person. Like technes-trial's, they are labelled as invented and must never be copied into a real workspace.
- An implementation that can't take `{claims}` runs only the classes that need no claims (`keep/passing`, `keep/approve`). The others are reported as not run, not as failed.
- An implementation with no writing tools (for example `--read-only`, or the prose baseline) runs only the `use/` classes, and `keep/` is reported as not run for it.
- The technes README's Status says a benchmark is left to later work. It links here once a first report exists.
