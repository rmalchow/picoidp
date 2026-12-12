## Why

Many changes were archived in quick succession and the specs have accreted: requirements that enumerate
cases instead of stating the rule, the same statement made in several requirements, rationale and change
references that belong in changes, and long run-on sentences. Specs are current truth and should read
terse and normative.

## What Changes

Wording only. **No behaviour changes**: every requirement keeps its meaning, and every scenario that pins
a distinct behaviour is kept. The main kinds of cuts:

- enumerations replaced by the general rule they instance (the instances stay as scenarios);
- statements repeated across requirements kept in one home;
- rationale ("because…", "so that…"), change names and design references removed;
- internal implementation detail that is not externally observable removed;
- run-on requirement sentences split; one term used for one thing;
- scenarios that restate the requirement without a concrete case, or duplicate another, removed.

Where a spec and the code disagree, the requirement's meaning was left as it is; the mismatches are
listed for a follow-up change rather than resolved here.

## Impact

`openspec/specs/*` only. No code, configuration, data or API changes.
