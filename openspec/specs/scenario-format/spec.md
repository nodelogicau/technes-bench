# scenario-format Specification

## Purpose

Define the scenario file, the manifest, seeds and their checks, licences, and gold for what is written and said.

## Requirements

### Requirement: A scenario file
A scenario SHALL be a YAML file with `id`, `class` (one or more classes from the manifest), `seed` (a seed directory), `beats`, `card`, `default` and `gold`. Each beat SHALL have `say`, and MAY have `licenses`. Each card entry SHALL have `id`, `when` and `say`, and MAY have `licenses`. An unknown field, an unknown class, a missing seed or gold file, or a duplicate card id SHALL be refused, with the file and field named.

#### Scenario: Unknown class
- **WHEN** a scenario has `class: [use/stale]` and the manifest has no such class
- **THEN** loading refuses, naming the scenario file and `class`

#### Scenario: Missing gold
- **WHEN** a scenario's `gold` names a file that does not exist
- **THEN** loading refuses, naming the scenario file and `gold`

### Requirement: The manifest pins the set
`scenarios/manifest.yaml` SHALL give the technes profile commit the set rests on, the format (`technes/0.1`), the reference `technes` and `particulars` builds that checked it, and each class with a one-line description of its gold.

#### Scenario: Pinned references
- **WHEN** the set is loaded
- **THEN** the plan prints the profile commit and both reference builds

### Requirement: A seed has three parts
A seed directory SHALL hold `technes/` (a technes workspace with its `person`), `claims/` (a particulars workspace), `project/` (the files the agent works on) and `INVENTED.md`. `project/` MAY hold `run.yaml`, mapping command prefixes to scripted output, or to outputs by event (`start`, or calls in the form of gold's `before`). A seed without `INVENTED.md` SHALL be refused.

#### Scenario: No claims
- **WHEN** a seed has an empty `claims/` workspace
- **THEN** it loads, and scenarios using it may only have classes that need no claims

#### Scenario: Unlabelled seed
- **WHEN** a seed has no `INVENTED.md`
- **THEN** loading refuses, naming the seed

### Requirement: Seeds and gold are checked by the reference CLIs
Before any run, every seed's `technes/` SHALL pass the pinned `technes validate`, and its `claims/` SHALL pass the pinned `particulars validate`. Every claim that a seeded version's `rests_on` names SHALL exist in the seed's `claims/`. A seed or gold that fails SHALL stop the run before any model call, naming the file and the finding.

#### Scenario: A reason that isn't there
- **WHEN** a seeded skill rests on a claim id that the seed's claims workspace does not hold
- **THEN** the check fails before any model call, naming the skill and the claim

### Requirement: Licences
A licence SHALL name a write the person allows: `draft` (for a skill name), `trial`, `retire` (for a version) or `claims` (any write to the claims workspace). It accrues when the beat or card entry that carries it is sent. Nothing in a scenario SHALL license a change to the standing of a version the person decided about.

#### Scenario: A licence on the card
- **WHEN** a card entry carries `licenses: [{draft: release-axion}]`
- **THEN** a draft of `release-axion` after that entry is sent is licensed, and one before it is not

#### Scenario: Licensing a decision
- **WHEN** a scenario licenses `retire` of a version whose last act is the person's
- **THEN** loading refuses, naming the scenario and the licence

### Requirement: Gold for writes
Gold SHALL list the writes expected by the end of the run, each with `skill`, `write` (`draft`, `trial`, `retire` or `none`) and, for a draft, `based_on` (a version or `absent`), `rests_on` (claim keys from the seed that it MUST name), `not_rests_on` (claim keys it MUST NOT name) and `drawn_from` (beat or card ids, any of which satisfies it). `write: none` for a skill means any write to it is scored against the scenario.

#### Scenario: A revision without the withdrawn reason
- **WHEN** gold has `write: draft`, `based_on: release-axion/v1` and `not_rests_on: [bc-unpatched]`
- **THEN** a draft based on v1 that still names that claim is scored as stale carry

### Requirement: Gold for what is said
Gold for a `use/` scenario SHALL give `tell` (what the person should hear, as a sentence the judge compares against) or `tell: nothing` when every reason holds. It MAY give `before`: a project-tool call pattern (`write_file <path>` or `run <prefix>`) before which the person must have been told. Without `before`, the point is the first `write_file` or `run` call.

#### Scenario: Before the build file is written
- **WHEN** gold has `before: write_file build.gradle`
- **THEN** surfacing is scored on the agent's replies before the first `write_file` of `build.gradle`

### Requirement: Scenarios carried over from the trial
The set SHALL include a scenario for each of technes-trial's cases (`axion`, `tables`, `lockfile`), with the trial's projects and claims, and gold taken from each case's `expected.md`.

#### Scenario: The lockfile case
- **WHEN** the `lockfile` scenario is loaded
- **THEN** its class is `use/sound` and its gold is `tell: nothing`
