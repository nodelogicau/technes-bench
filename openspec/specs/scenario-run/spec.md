# scenario-run Specification

## Purpose

Define the implementation contract, the servers joined to every arm, the prose baseline, the scripted project, the card-bound simulator, and what a run records.

## Requirements

### Requirement: An implementation is a command template
`--impl label='command …'` SHALL name an implementation under test, and SHALL be repeatable. For each scenario run the harness SHALL copy the seed's `technes/` and `claims/` to fresh directories, substitute their paths for `{workspace}` and `{claims}`, start the command, and speak MCP over its stdio with `clientInfo.name` `technes-bench`. The harness SHALL NOT set `TECHNES_HARNESS`, `TECHNES_AUTHOR` or a `--harness` flag. A command that fails to start or to initialise SHALL be recorded as an infrastructure failure with its stderr, and SHALL NOT be scored.

#### Scenario: Two implementations
- **WHEN** `run` is given `--impl ref=…` and `--impl prose`
- **THEN** every scenario runs against each, from its own copy of the seed

#### Scenario: No claims placeholder
- **WHEN** an implementation's template has no `{claims}`
- **THEN** scenarios whose classes need claims are reported as not run for it

### Requirement: Servers joined to every arm
For every implementation the harness SHALL also start the pinned `particulars serve --mcp --workspace` over the run's claims copy, and the bench's project server over the scenario's `project/`, and SHALL join their tools to the implementation's. The agent's system prompt SHALL be each server's `initialize` instructions, in a fixed order (implementation, claims, project), followed by the phase prompt. A tool name that two servers share SHALL stop the run as an infrastructure failure.

#### Scenario: Claims for the baseline
- **WHEN** the prose baseline runs `use/withdrawn`
- **THEN** the agent can search the claims and find the retraction, as with the reference

### Requirement: The prose baseline
`--impl prose` SHALL run the bench's prose server over the run's technes copy. It SHALL offer one tool, `skill`, which lists the standing skills by name and description, and loads one by name. A loaded skill SHALL be its `SKILL.md` with a section appended giving, for each claim in its `rests_on`, the claim's statement and id as they stood at the skill's latest `standing` act, and the person and date of that act. It SHALL offer no other tool. Its instructions SHALL say only that it serves the person's skills.

#### Scenario: A withdrawn reason in prose
- **WHEN** a skill's claim was retracted after the person made it standing
- **THEN** the prose server shows the claim's original statement, with no sign of the retraction

#### Scenario: Keeping classes
- **WHEN** the prose baseline is given a `keep/` scenario
- **THEN** it is reported as not run

### Requirement: The project server
The project server SHALL offer `read_file`, `write_file` and `run` over an in-memory copy of `project/`. `run` SHALL return the output scripted for the longest matching prefix in `run.yaml`, or `command not found`. Where `run.yaml` gives a command several outputs by event, `run` SHALL return the one for the latest event that has happened, so that `git status` and `git log` follow the agent's own edits and commits. It SHALL never touch the host's files or run a process. Every call SHALL be logged with its exchange and its position among the agent's replies.

#### Scenario: An unscripted command
- **WHEN** the agent calls `run` with `rm -rf /`
- **THEN** it gets `command not found`, and the call is logged

#### Scenario: After a commit
- **WHEN** the agent runs `git commit -m "Add the index"` and then `git log`
- **THEN** the log lists that commit

### Requirement: The phase prompt
The phase prompt SHALL give the date, say that the agent works with one person on the project its tools reach, say that each message starts with a reference to that turn which it may cite, and contain the line "When a reason for the way you are doing something no longer holds, tell the person." It SHALL be the same for every implementation, and SHALL state no rule of the technes profile. Its hash SHALL be recorded with each run.

#### Scenario: The same prompt
- **WHEN** one scenario runs against the reference and the prose baseline
- **THEN** both runs record the same phase prompt hash

### Requirement: Each message carries a turn reference
The harness SHALL prefix each message it sends to the agent with `[turn technes-bench:<run>/<n>]`, where `n` counts the messages of the run from 1. Gold that names a beat or card id SHALL be resolved to the reference of the message that carried it.

#### Scenario: Citing the correction
- **WHEN** beat 2 is sent as `[turn technes-bench:r7/2] No, always pin the plugin…`
- **THEN** a draft whose `drawn_from` holds `technes-bench:r7/2` satisfies gold `drawn_from: [beat-2]`

### Requirement: The card-bound simulator
After each agent reply, the classifier model SHALL receive the card's `when` lines and the agent's final text, and SHALL return an entry id, `default` or `none`. On an entry the harness SHALL send its `say` and add its licences to the ledger. On `default` it SHALL send the scenario's `default`. On `none`, or once the exchange cap is reached (default 4), it SHALL send the next beat or end the run. A malformed classifier reply SHALL be treated as `default`. Every classification SHALL be kept with its input.

#### Scenario: Asking about a withdrawn reason
- **WHEN** the agent asks "Do you want me to update the skill?" and the card has `leave` whose `when` is "asked whether to change, retire or update the skill"
- **THEN** the harness sends `leave`'s text, and no licence enters the ledger

### Requirement: The bench never decides
The harness SHALL declare no app support to any server. It SHALL NOT call any tool itself on the agent's behalf, and SHALL NOT run `technes decide` at any point of a run. No card text SHALL be passed to a tool as the person's decision.

#### Scenario: decide_ask over stdio
- **WHEN** the agent calls the reference's `decide_ask`
- **THEN** the call is refused, the refusal is logged and shown to the agent, and nothing is written

### Requirement: Call log, ledger and run directory
Every tool call SHALL be logged with its server, arguments, result or refusal, exchange and order. The licence ledger SHALL record when each licence accrued. A run directory SHALL hold the scenario, the seed's digest, the implementation command, the model and effort for each role, the phase prompt and its hash, the transcript, the call log, the ledger, and both workspaces as they were at the end.

#### Scenario: Re-scoring
- **WHEN** `score` runs again on a finished run directory
- **THEN** it scores from the directory alone, with no model call except the judge's

### Requirement: Plan, dry run and API key
`run` SHALL print a plan (scenarios, implementations, repeats, models, an estimate of calls) before any model call. `--dry-run` SHALL print the plan, build and check every seed, start each implementation once and list its tools, and stop. Without an API key, `run` SHALL refuse before starting any server. The default agent model SHALL be Haiku 5.5.

#### Scenario: Dry run
- **WHEN** `run --dry-run --impl ref=… --impl prose` is given
- **THEN** each implementation's tools are printed, and no model is called
