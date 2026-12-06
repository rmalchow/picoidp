## Decisions

- **Capitals in combinations.** §6 writes "Password + authenticator code"; the app joins the same
  words the single kinds use ("Password + Authenticator code"), so one kind always reads the same.
- **Every field keeps its line.** New events carry both `amr` and `factors`; both are shown in words
  rather than hiding `amr`, as the spec shows one line per field.
