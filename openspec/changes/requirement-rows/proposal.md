## Why

In the client editor, Sign-in requirement put the labels of four of its five settings above their toggles,
two to a row, while Methods and every Protocol row put the label in a column to the left: the section read
as two forms. And whether a client follows the server or has its own requirement was only implied: a hint
under Methods ("None on: the server's") explained the one case where "off" meant "the server's".

## What Changes

- All rows of Sign-in requirement have the label in the label column, as Protocol's do (the form's existing
  `beside` layout).
- A first row, **Defaults: Use the server's**, on while the client stores none of the five settings. While
  on, the five show the server's setting, faded and not operable. Switching it off makes them the client's
  own, starting from the server's (so Methods starts with the server's methods on); switching it on clears
  them. Settings the server enforces or does not offer stay locked in both cases.
- The Methods hint goes. The Groups claim hint ("With the groups scope: …") goes too; the documentation
  explains the claim.

The API does not change: "Use the server's" is never sent, it is derived from the five stored values.
A client switched off from defaults but saved with nothing changed is still a client using the server's.

## Impact

- `attr-form.ts`: two generic field properties, `local` (a toggle kept in the form, never sent) and
  `follows`/`inherited` (a field shown faded with an inherited value while a local toggle is on).
- `fields.ts`: the toggle and the five followers; texts in 7 languages; `docs/users/admin-app.md`.
- Spec `admin-ui`, requirement "Client editor".
