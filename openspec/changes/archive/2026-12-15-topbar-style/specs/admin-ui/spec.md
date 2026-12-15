## ADDED Requirements

### Requirement: Top bar style editing
The Theme editor SHALL offer the top bar style as three choices (`follow`, `dark`, `accent`) and the logo plate as
two (`none`, `light`), after the shadow. Each choice's preview SHALL draw the top bar in that style, and a logo in
the preview SHALL sit on a plate only where the plate rule of the theming capability draws one. Changing either
choice SHALL enable Save; Save SHALL store both with the other fields of the theme.

#### Scenario: Accent previewed
- **WHEN** an administrator opens the Theme editor of the default theme with the accent `#c2410c` and selects the top bar `accent`
- **THEN** the preview's bar is `#c2410c` with white text, and Save becomes enabled

#### Scenario: Plate in the preview
- **WHEN** the top bar is `follow` and the logo plate is `light`
- **THEN** the preview's light scheme shows the logo without a plate, and the dark scheme shows it on a light plate
