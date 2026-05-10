---
title: "fix: Count filtering, --limit flag, field→count param, and --drug search precision"
type: fix
status: active
date: 2026-05-09
---

# fix: Count filtering, --limit flag, field→count param, and --drug search precision

## Summary

Fix four bugs in the OpenFDA CLI discovered during live GLP-1 drug analysis: count commands send `?field=` instead of `?count=` (API rejects it), count commands lack search filter flags, list commands have no `--limit` flag, and `--drug` matches concomitant medications instead of the primary drug.

---

## Problem Frame

During a live analysis of semaglutide/tirzepatide/retatrutide adverse events, the count commands returned HTTP 400 (wrong query param name), couldn't filter by drug/reaction (missing flags), list commands returned only 1 result (no limit control), and `--drug tirzepatide` returned reports where tirzepatide was drug #24 of 48 (too broad).

---

## Requirements

- R1. Count commands send `?count=<field>` not `?field=<field>` to the OpenFDA API
- R2. Count commands accept the same search filter flags as their sibling list commands (e.g., `drug-events count --drug ozempic --field patient.reaction.reactionmeddrapt.exact`)
- R3. List commands accept `--limit N` to control result count (OpenFDA defaults to 1 without it)
- R4. `--drug` flag searches `openfda.brand_name` (exact match) in addition to `medicinalproduct` (broad match), with brand name taking precedence

---

## Scope Boundaries

- No generator-level changes (tracked in issue #862)
- No adding count commands for resources that don't have them
- No changes to promoted/single-resource commands beyond what R3 requires
- No changes to sync pagination (confirmed working correctly)

---

## Context & Research

### Relevant Code and Patterns

- `internal/cli/openfda_search.go` — `openFDASearchFields` map + `buildOpenFDAParams()` function. All search-to-query composition goes through here. The `buildOpenFDAParams` function passes unknown keys through as-is (e.g., `limit`, `skip`, `count`), and composes known keys into a `search=` param.
- `internal/cli/drug-events_list.go` — pattern for search flags: declare `var flag*` variables, register with `cmd.Flags().StringVar(...)`, populate `params[key]` in RunE, call `buildOpenFDAParams(params)`.
- `internal/cli/drug-events_count.go` — current count command: only `--field` flag, puts `params["field"]`.
- 4 count files total: `drug-events_count.go`, `device-events_count.go`, `drug-recalls_count.go`, `food-recalls_count.go`.
- 4 list files with search flags: `drug-events_list.go` (8 flags), `device-events_list.go` (6 flags), `drug-recalls_list.go` (8 flags), `food-recalls_list.go` (7 flags).

---

## Key Technical Decisions

- **Rename `field` → `count` in buildOpenFDAParams, not at each call site:** Add a `"field"` entry to `buildOpenFDAParams` that rewrites the key to `"count"` in the output map. This fixes all 4 count commands in one place. The alternative (changing `params["field"]` to `params["count"]` in each count file) would also work but is less centralized.
- **Brand-name precedence for `--drug`:** When `--drug` is set, search `openfda.brand_name.exact` first. If the user passes a generic name, the exact match will miss and the broad `medicinalproduct` match catches it. Implemented as: compose both into an OR clause in the search string — `(openfda.brand_name.exact:"OZEMPIC"+OR+patient.drug.medicinalproduct:"ozempic")`.
- **`--limit` as a pass-through param:** OpenFDA accepts `limit=N` as a standard query param. Adding it as a flag and putting `params["limit"]` will pass through `buildOpenFDAParams` unchanged (not in `openFDASearchFields`). Simple and correct.

---

## Open Questions

### Resolved During Planning

- **Why did count return no error?** — It does return HTTP 400 `{"error":{"code":"BAD_REQUEST","message":"Invalid parameter: field"}}`. The CLI surfaces this correctly when stderr is visible.
- **Is sync batch size broken?** — No. Sync uses `limit=100` and `max-pages=100` (up to 10,000 items). The earlier 53 was an incremental sync, not full. Dropped from scope.

### Deferred to Implementation

- **Should the OR clause for brand_name use `.exact` suffix?** — Yes for brand names (they're short, exact strings). Verify with a `--dry-run` test during implementation.

---

## Implementation Units

- U1. **Fix field→count param renaming**

**Goal:** Make count commands send `?count=<field>` instead of `?field=<field>`.

**Requirements:** R1

**Dependencies:** None

**Files:**
- Modify: `internal/cli/openfda_search.go`

**Approach:**
In `buildOpenFDAParams`, add special handling for the `"field"` key: when encountered, output it as `"count"` in the result map instead of passing through as-is. This is a 3-line addition to the pass-through branch.

**Patterns to follow:**
- The existing pass-through logic in `buildOpenFDAParams` (line 131-134) — add a key-rename check before the fallback.

**Test scenarios:**
- Happy path: `buildOpenFDAParams({"field": "patient.reaction.reactionmeddrapt.exact"})` returns `{"count": "patient.reaction.reactionmeddrapt.exact"}`
- Happy path: `buildOpenFDAParams({"field": "receiptdate", "drug": "ozempic"})` returns `{"count": "receiptdate", "search": "patient.drug.medicinalproduct:\"ozempic\""}`
- Edge case: `buildOpenFDAParams({"field": ""})` — empty field is skipped (existing empty-check at line 128)

**Verification:**
- `openfda-pp-cli drug-events count --field patient.reaction.reactionmeddrapt.exact --dry-run` shows `?count=...` not `?field=...`
- `openfda-pp-cli drug-events count --field patient.reaction.reactionmeddrapt.exact --json` returns actual count data (not HTTP 400)

---

- U2. **Add search filter flags to count commands**

**Goal:** Each count command gets the same search filter flags as its sibling list command, so users can filter counts (e.g., `drug-events count --drug ozempic --field patient.reaction.reactionmeddrapt.exact`).

**Requirements:** R2

**Dependencies:** U1 (count must send `?count=` for results to be meaningful)

**Files:**
- Modify: `internal/cli/drug-events_count.go`
- Modify: `internal/cli/device-events_count.go`
- Modify: `internal/cli/drug-recalls_count.go`
- Modify: `internal/cli/food-recalls_count.go`

**Approach:**
For each count command, copy the flag declarations and `params[]` assignments from the corresponding list command. The `buildOpenFDAParams` call already exists in each count file, so the new params will be composed into the `search=` query automatically.

Flag mapping per count command:
- **drug-events count** ← drug-events list flags: `--drug`, `--reaction`, `--serious`, `--outcome`, `--country`, `--from`, `--to`, `--sex`
- **device-events count** ← device-events list flags: `--device`, `--manufacturer`, `--code`, `--type`, `--from`, `--to`
- **drug-recalls count** ← drug-recalls list flags: `--product`, `--firm`, `--class`, `--status`, `--reason`, `--state`, `--from`, `--to`
- **food-recalls count** ← food-recalls list flags: `--product`, `--firm`, `--class`, `--reason`, `--status`, `--from`, `--to`

**Patterns to follow:**
- `internal/cli/drug-events_list.go` lines 15-20 (flag declarations) and lines 35-52 (params population) — copy this pattern into each count command.

**Test scenarios:**
- Happy path: `drug-events count --drug ozempic --field patient.reaction.reactionmeddrapt.exact --dry-run` shows `?search=patient.drug.medicinalproduct:"ozempic"&count=patient.reaction.reactionmeddrapt.exact`
- Happy path: `device-events count --device "INSULIN PUMP" --field event_type --json` returns filtered counts
- Happy path: `drug-recalls count --firm "Pfizer" --field classification --json` returns filtered counts
- Edge case: count with no search flags still works (just `--field`) — backward compatible

**Verification:**
- `openfda-pp-cli drug-events count --drug ozempic --field patient.reaction.reactionmeddrapt.exact --json` returns reaction counts filtered to ozempic (not the entire database)
- All four count commands accept their filter flags without `unknown flag` errors

---

- U3. **Add --limit flag to list commands**

**Goal:** List commands accept `--limit N` so users can control how many results are returned (OpenFDA defaults to 1 without it).

**Requirements:** R3

**Dependencies:** None

**Files:**
- Modify: `internal/cli/drug-events_list.go`
- Modify: `internal/cli/device-events_list.go`
- Modify: `internal/cli/drug-recalls_list.go`
- Modify: `internal/cli/food-recalls_list.go`

**Approach:**
Add `--limit` as an integer flag (default 25) to each list command. In RunE, set `params["limit"] = strconv.Itoa(flagLimit)`. The `buildOpenFDAParams` function passes `limit` through as-is (it's not in `openFDASearchFields`), and OpenFDA accepts `limit=N` natively.

Default of 25 matches the existing hint text at line 88: `"Showing %d results. To narrow: add --limit..."`. OpenFDA max is 1000.

**Patterns to follow:**
- Existing flag declaration pattern in each list file.
- The `limit` key is already mentioned in `buildOpenFDAParams` comments as a pass-through.

**Test scenarios:**
- Happy path: `drug-events list --drug aspirin --limit 5 --json` returns exactly 5 results
- Happy path: `drug-events list --drug aspirin --json` (no --limit) returns 25 results (the default)
- Edge case: `--limit 0` — OpenFDA treats 0 as "return metadata only, no results" (valid use case for getting total count without data)
- Edge case: `--limit 1001` — OpenFDA rejects with 400; the CLI should surface the error cleanly (existing `classifyAPIError` handles this)

**Verification:**
- `openfda-pp-cli drug-events list --drug aspirin --limit 10 --json | jq '.results.meta.results.limit'` returns `10`
- Default invocation without `--limit` returns a useful number of results instead of just 1

---

- U4. **Improve --drug search precision with brand_name OR**

**Goal:** `--drug` searches both `openfda.brand_name` (exact, primary drug identity) and `patient.drug.medicinalproduct` (broad), so brand names like "Ozempic" match precisely while generic names like "semaglutide" still work.

**Requirements:** R4

**Dependencies:** None

**Files:**
- Modify: `internal/cli/openfda_search.go`

**Approach:**
Change the `"drug"` entry in `openFDASearchFields` from a simple string search to a composite search. Add a new type `"brand_or_generic"` to the search field types. In `buildOpenFDAParams`, when the type is `"brand_or_generic"`, emit an OR clause: `(openfda.brand_name.exact:"VALUE"+OR+patient.drug.medicinalproduct:"value")`.

The brand_name search uses `.exact` and uppercase (brand names are stored uppercase in OpenFDA). The medicinalproduct search uses quoted string (existing behavior, case-insensitive in Elasticsearch).

**Patterns to follow:**
- The existing `"boolean"` type handling in `buildOpenFDAParams` switch statement — add a new case for `"brand_or_generic"`.

**Test scenarios:**
- Happy path: `--drug ozempic` matches Ozempic reports (brand_name.exact) — should return ~57,000 total
- Happy path: `--drug semaglutide` matches semaglutide reports (medicinalproduct) — should return ~6,600 total
- Happy path: `--drug "OZEMPIC"` — already uppercase, exact match works directly
- Edge case: `--drug "sodium oxybate"` — no brand_name.exact match, falls through to medicinalproduct match
- Integration: `drug-events count --drug ozempic --field patient.reaction.reactionmeddrapt.exact` — combined with U1+U2, returns Ozempic-specific reaction counts

**Verification:**
- `openfda-pp-cli drug-events list --drug ozempic --dry-run` shows search query containing `openfda.brand_name.exact` OR clause
- `openfda-pp-cli drug-events list --drug tirzepatide --json` returns reports where tirzepatide is the primary drug, not concomitant

---

## System-Wide Impact

- **Interaction graph:** Changes to `buildOpenFDAParams` (U1, U4) affect all 26 files that call it. The `field→count` rename (U1) is safe because only count commands use `params["field"]`; no list or promoted command uses that key. The `brand_or_generic` type (U4) only applies to the `"drug"` entry, which is only populated by drug-events commands.
- **Error propagation:** No changes — existing `classifyAPIError` handles all API errors.
- **Unchanged invariants:** Sync pagination, promoted commands, and transcendence features are unaffected.

---

## Risks & Dependencies

| Risk | Mitigation |
|------|------------|
| `field→count` rename could affect a non-count command | Verified: only count commands put `params["field"]`. No list or promoted command uses that key. |
| OR clause in drug search changes result semantics | The OR is strictly additive — every result the old query returned is still returned, plus brand_name matches. Users who want the old behavior can use the API directly. |
| `--limit` default of 25 changes existing behavior | Current effective default is 1 (OpenFDA's default). 25 is strictly better UX. |

---

## Sources & References

- OpenFDA API docs: https://open.fda.gov/apis/
- Related generator issue: https://github.com/mvanhorn/cli-printing-press/issues/862
- GLP-1 analysis session that surfaced these bugs (2026-05-09)
