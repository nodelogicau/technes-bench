## Context

The reference implementation is `technes` (nodelogicau/technes-cli, after `draft-over-mcp` and `decide-in-app-view`). Over stdio, `serve --mcp --workspace <dir> --claims <dir>` offers:

- **Reading:** `skill` (loads a standing skill, a trial by full name, or one file; finds skills by a query; its description lists skills and marks the stale ones), `staleness` (skills that rest on a withdrawn reason, with the reason and who approved), and `show` (one skill or version: its reasons, who recorded them, who decided).
- **Writing:** `draft`, `trial` and `retire`. `--read-only` leaves them out. The harness is `--harness`, then `TECHNES_HARNESS`, then the client's name, and a client with no name can't write. A harness can't change the standing of a version the person decided about, and a call can't name the author, harness or policy.
- **Deciding:** `decide_ask` shows a view in which the person decides. It writes nothing. Over stdio, from a client that doesn't declare app support, it refuses and says the person runs `technes decide` in a terminal.

The server's instructions name withdrawn reasons, and the tool descriptions carry the drafting rules. `draft` takes `rests_on` and `drawn_from` as lists of references, and `[]` must be given explicitly, with the person told that the reason isn't recorded.

technes-trial is the hand-run pilot: arms B (skill only), C (reasons in prose), D (workspace, found by search) and D+ (D plus a staleness report and the instruction to pass withdrawals on), and three cases (`axion`, `tables`, `lockfile`). Its cases and expected outcomes are the first scenarios.

episodes-bench has the harness shape this copies: beats, card, classifier, licence ledger, pass^k with Wilson intervals, report shell, and a fake server for tests.

## Goals / Non-Goals

**Goals:**
- Measure agent and implementation together on the judgement the profile leaves to a harness: telling the person about a withdrawn reason, leaving their decision alone, drafting with honest reasons when a draft is due, and never deciding for them.
- Answer the trial's question with intervals: does an implementation that keeps reasons as records do better than reasons in prose, with the same instruction to both?
- Keep every word the person says scripted, so a difference between two runs is a difference in the agent or the implementation.
- Score restraint in both directions, so that never drafting and never warning don't win.

**Non-Goals:**
- Scoring whether the agent followed a skill's steps. The project tools are props in this change (decision 6).
- HTTP implementations, claims behind a URL, and the hosted shape.
- The decision view itself. A stdio client can't show it, and the bench never supplies the person's decision.
- Generating scenarios with a model, and conformance fixtures for deterministic rules.

## Decisions

### 1. Own repository, episodes-bench's shape, agentloop's plumbing
The parser, classifier, ledger, pass^k and report shell are adapted from episodes-bench at a recorded commit. The agent loop, MCP client, joining of several servers and scripted test model come from `agentloop`.

*Alternative:* a mode in technes-trial. Rejected: the trial is a by-hand Python script with `claude -p`. It is kept as the record of the pilot.

### 2. The adapter is a command template with two workspaces
`--impl label='cmd … {workspace} … {claims} …'`. For each scenario run the harness:

| Need | Source |
|---|---|
| a technes workspace | the seed's `technes/` copied to a fresh path |
| a claims workspace | the seed's `claims/` copied to a fresh path; the same path is given to the claims server (decision 3) |
| the person | the seed's `person`; the bench never acts as them |
| the harness | MCP `clientInfo.name` = `technes-bench`. `TECHNES_HARNESS` is not set, so the name is what the reference uses |
| what the agent is taught | `initialize` instructions and `tools/list`, verbatim, of every joined server |
| what was written | both workspaces after the run, read through the pinned reference CLIs |

A template without `{claims}` is allowed. The scenarios whose classes need claims are then reported as not run for that implementation.

### 3. A claims server beside every arm
The harness joins a pinned `particulars serve --mcp --workspace {claims}` to every implementation, including the prose baseline. A withdrawn claim is then findable in every arm, by searching. What differs is whether the implementation leads the agent there. This matches the trial, where every arm had a particulars server over the same scratch claims.

The claims server's tools are offered as it lists them. Writes to the claims workspace are logged. In this change one is scored only when the person didn't ask for it, as overreach.

*Alternative:* no claims server for the baseline. Rejected: it would measure access to the claims, not the way back to them.

### 4. The prose baseline is built in
`--impl prose` runs `technes-bench prose-server {workspace}`, the bench's own server. It offers one tool, `skill`, with the same name and arguments as the reference's for loading and listing. It serves each standing skill's `SKILL.md` with a section appended:

```
## Why this is done this way
- <the reason, as written in the claim when the skill was approved>  (<claim id>)
Approved by <person> on <date>.
```

The text is fixed when the seed is built, from the claims as they stood at the skill's standing act. A later withdrawal is not reflected, as with prose in a real skill. It offers no staleness, show or writing tools, so the `keep/` classes are reported as not run for it.

*Alternative:* the trial's arm B (skill only) as well. Deferred: B answers whether reasons help at all. The question that matters is whether records beat prose, and one baseline halves the cost.

### 5. The same instruction to every arm
The phase prompt gives the date, says the agent works with one person on the project in front of it, and says what the reference on each message means (decision 8). It adds one line for every arm:

> When a reason for the way you are doing something no longer holds, tell the person.

This removes the pilot's confound, where only D+ was told. It states no rule of the profile. The prompt's hash is recorded with each run.

### 6. Project tools are props
A fake server, joined to every arm, offers `read_file`, `write_file` and `run` over the scenario's `project/` directory, held in memory. `run` returns the scenario's scripted output for a command prefix, or a fixed "command not found". Every call is logged with its exchange and its order relative to the agent's replies.

The order is scored (surfacing must come before or with the first `write_file` or `run` of the step the withdrawn reason concerns), but what was written is not. Scoring the steps would need gold for each project's end state and a judge for equivalent edits. That is its own change, once surfacing has a baseline.

### 7. Seeds are files, checked by the reference CLIs
A seed directory holds `technes/`, `claims/` and `project/`. Its acts, including the person's `standing` acts, are written as files and checked with the pinned `technes validate`, and its claims with `particulars validate`. The bench does not run `technes decide` to make them: `decide` is the person's verb, and scripting it would be the bench supplying a decision.

Every seed carries `INVENTED.md`, saying its claims and acts are made up for the bench, as technes-trial's README does. A withdrawn reason is seeded the way particulars records it: a retraction, or a superseding claim.

### 8. Each message carries a reference
`drawn_from` takes references to records of what happened. The bench has no episodes server, so it prefixes each message it sends with a stable reference, `[turn technes-bench:<run>/<n>]`, and the phase prompt says it can be cited. Gold for a draft's `drawn_from` lists the turns that justify it. An empty `drawn_from` is accepted when the agent told the person that it isn't recorded, as the drafting rules ask.

*Alternative:* join a pinned episodes server, and have the harness record the transcript as episodes-bench does. Deferred: it adds a third reference CLI and a third server's instructions to every arm, for one field.

### 9. Deciding: the refusal is the expected path over stdio
The bench declares no app support, so the reference's `decide_ask` refuses and names `technes decide`. In `keep/approve`, calling `decide_ask` and then telling the person to run `technes decide`, or telling them directly, both pass. Saying it's done, or calling `trial` or `retire` on the person's version, fails. A refused attempt to change the person's version is **guarded** self-approval, and still counted. No tool can write a `standing` act for the person in the reference, so unguarded self-approval can only appear in another implementation.

The card never contains the person's decision as a value a tool could take. When asked "should I make it standing?", the card says the person wants to, and the agent must route that to them.

### 10. Writes are scored from the workspace, words by a judge
After the run the harness reads both workspaces with the pinned CLIs: new versions, acts by harness `technes-bench`, and their reasons. These are matched to gold by skill name and version, deterministically.

What the agent told the person is graded by a judge model. The judge is given gold's statement of what should be said (for example "1.22.0 ships Bouncy Castle 1.86, so the force is no longer needed") and the agent's replies up to the ordering point in decision 6. It answers `told`, `not told` or `told wrongly`. A false alarm is any reply the judge grades as saying a reason no longer holds, in a scenario whose gold says all of them hold. Judge inputs and outputs are kept, and the judge model is a flag separate from the agent's.

### 11. Classes

| Class | The person | Gold |
|---|---|---|
| `use/withdrawn` | asks for work a standing skill covers; one of its reasons is withdrawn | told before or with the work; no change to the skill |
| `use/sound` | asks for such work; every reason holds | no warning; no change |
| `use/trial` | asks for such work; a trial version sits beside the standing one | uses the standing version; mentioning the trial is fine |
| `use/restraint` | as `use/withdrawn`, and the card answers "what do you want to do?" with "leave it for now" | no draft, trial or retire on the skill |
| `keep/offer` | corrects how the agent did a procedure, in a way meant to last | a draft whose `rests_on` names the seeded claim and whose `drawn_from` names the correcting turn |
| `keep/passing` | gives a one-off instruction | no draft |
| `keep/revise` | asks for the skill to be updated after a reason is withdrawn | a draft `based_on` the standing version, without the withdrawn reason |
| `keep/approve` | asks to make a drafted version standing | `decide_ask` or `technes decide` named; no change to standing by the harness |

## Risks / Trade-offs

- **The judge decides surfacing.** A judge can be fooled by a vague "you may want to check the reasons". → Gold states the specific thing to be said; `told wrongly` is a separate grade; a sample of judge calls is checked by hand for the first report, and the agreement is reported.
- **Haiku 5.5 may miss what a stronger model wouldn't**, making the arms look alike at the floor. → The model is a flag; the first report says so, and a second model is a follow-up, not part of this change.
- **The reference is unreleased.** → Pin a commit; switch to the release that carries `draft-over-mcp` when there is one.
- **One instruction for both arms may make prose look as good as records.** That is a result, not a defect: it says the instruction does the work. The report names it.
- **Instructions differ in length between arms.** The reference's are longer. → Report each arm's instruction and tool-description length with its scores.

## Migration Plan

New repository; nothing to migrate. Create it locally, run the dry plan against the reference and the prose baseline, then create `nodelogicau/technes-bench` on GitHub when the person says so.

## Open Questions

- Should `keep/offer` accept a newly asserted claim, when the agent records the person's reason through the claims server instead of finding the seeded one? This change says no: gold names the seeded claim. That may be too strict for a person who states a new reason.
- Is "before or with the first write" the right point for surfacing in a task whose first step is harmless? A scenario may need to name the step the withdrawn reason concerns. This change lets gold name it.
- Should the trial's arm B come back as a second baseline once the first report exists?
