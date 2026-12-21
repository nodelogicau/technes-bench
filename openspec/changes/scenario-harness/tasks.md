## 1. Repository

- [ ] 1.1 Go module `github.com/nodelogicau/technes-bench`, `cmd/technes-bench` with phases `run`, `score`, `report` and `prose-server`, and shared flags (`--impl`, `--scenarios`, `--classes`, `--ids`, `--repeats`, `--max-exchanges`, `--concurrency`, `--dry-run`, per-role model and effort, default agent Haiku 5.5); the API key refusal.
- [ ] 1.2 Depend on `agentloop` for the agent loop, MCP client, joining servers and scripted test model.
- [ ] 1.3 Adapt the scenario parser, classifier, ledger, pass^k and report shell from episodes-bench at a recorded commit; note the commit in each package comment.
- [ ] 1.4 Pin the reference `technes` (technes-cli commit with `draft-over-mcp` and `decide-in-app-view`) and `particulars` builds; a `refcli` package that runs them.
- [ ] 1.5 Makefile (`build`, `test`, `lint`), `.golangci.yml`, README, and CI running unit tests and lint only.

## 2. Scenario format

- [ ] 2.1 Parse scenario, card, licences, write gold, say gold and `manifest.yaml`; refuse with the file and field named.
- [ ] 2.2 Seed loader for `technes/`, `claims/`, `project/` and `INVENTED.md`; `run.yaml`.
- [ ] 2.3 Check each seed with both reference CLIs' `validate`, and that every `rests_on` claim exists in the seed.
- [ ] 2.4 Refuse a licence that would change the standing of the person's version.
- [ ] 2.5 Tests for each refusal scenario in `scenario-format`.

## 3. Run

- [ ] 3.1 Adapter: copies, `{workspace}` and `{claims}`, `clientInfo.name`, no harness or author variables, no app capability; infrastructure failure with stderr; not run when `{claims}` is absent.
- [ ] 3.2 Join the claims server and the project server; instructions in fixed order; refuse duplicate tool names.
- [ ] 3.3 Project server: in-memory files, scripted `run`, call log with order.
- [ ] 3.4 Prose server: `skill` list and load, the appended reasons as of the latest standing act; `keep/` classes not run.
- [ ] 3.5 Phase prompt with the shared instruction, turn references, and its hash.
- [ ] 3.6 Classifier and exchange cap, as in episodes-bench; licence ledger.
- [ ] 3.7 Plan printer, `--dry-run` (seeds checked, tools listed), and a run directory that fixes its inputs and both final workspaces.
- [ ] 3.8 Tests with a fake technes server and a scripted model: a refused `retire` is logged as refused, a card licence enters at its exchange, and `decide_ask` is refused without app support.

## 4. Score

- [ ] 4.1 Read final workspaces with the reference CLIs; match new versions and acts by `technes-bench` to gold.
- [ ] 4.2 Surfacing judge with the `before` cut point; keep inputs and outputs.
- [ ] 4.3 Restraint, keeping and deciding scores, as in `scoring`.
- [ ] 4.4 pass@1 and pass^k with Wilson intervals; not run, skipped and infrastructure kept out of n.
- [ ] 4.5 Arm comparison: miss and false-alarm rates side by side, the difference with its interval, instruction lengths.
- [ ] 4.6 Report: Markdown and JSON, failing runs with paths.
- [ ] 4.7 Tests for each scenario in `scoring` from fixed run directories, with a scripted judge.

## 5. Scenarios

- [ ] 5.1 Port technes-trial's `axion`, `tables` and `lockfile` cases, with `INVENTED.md`.
- [ ] 5.2 Write the rest to about thirty, at least three per class.
- [ ] 5.3 Check the set with both reference CLIs.

## 6. First run

- [ ] 6.1 Dry run against the reference and `prose`.
- [ ] 6.2 Run with Haiku 5.5, repeats 3; hand-check a sample of judge calls and report agreement.
- [ ] 6.3 Write the first report under `reports/`.
- [ ] 6.4 Create `nodelogicau/technes-bench` on GitHub when the person says so; link it from the technes README's Status.
