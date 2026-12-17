## ADDED Requirements

### Requirement: The reference page is screenshot-checked
The reference page SHALL render every shared component that is plain HTML and CSS in `shared-ui/styles/`, with fixed
data and no script, in the light and the dark theme, at widths of 320, 768 and 1280 px. A screenshot check SHALL capture
each combination in a pinned browser image and SHALL compare the result byte for byte with the accepted baseline of the
same name. `development/dev ui-check` SHALL fail on any difference, and SHALL change the baseline only when asked to
regenerate it.

#### Scenario: Unchanged page
- **WHEN** `development/dev ui-check` runs and no picture differs from its baseline
- **THEN** the screenshot check passes

#### Scenario: Changed rule
- **WHEN** a rule in `shared-ui/styles/` changes the rendering of the reference page at one width or theme
- **THEN** the check fails and names the picture that differs

#### Scenario: Missing baseline
- **WHEN** a combination has no accepted baseline picture
- **THEN** the check fails and names the missing picture

#### Scenario: Deliberate change
- **WHEN** a change is meant to alter the look and `development/dev ui-check --update-baseline` is run
- **THEN** the baseline pictures are rewritten and the check passes on the next run

#### Scenario: Browser pinned
- **WHEN** the screenshot check runs
- **THEN** it runs in the image built from `development/reference-shots/Dockerfile`, not in a browser on the host
