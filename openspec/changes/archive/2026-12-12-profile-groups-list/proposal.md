## Why

The owner, on My profile's Groups page (added by membership-requests): "use the full list / filter / paginate
component for the profile, and render the full chip as well. "apply" buttons are too heavy. for "your groups" /
"available groups" - sub-tab?" And on the four sections: "same fontsize etc: "My Apps", "Groups" (sub tabs
underneath), "Profile" and "Security" - currently, we have 3 different card headlines on 4 sections".

## What Changes

- **Kit.** The admin app's list machinery moves to the kit unchanged: `Paging` (cursor paging shown as numbered
  pages), `idp-pager`, the `Page<T>` type, and the list look from the admin `styles.scss` into the new partial
  `kit/src/styles/_lists.scss` (kind accents, `.card.flush`, `.toolbar`, `.search-field`, `.rows`/`.row`,
  `.lrow` columns, `.list-foot`, `.empty`, `.big-ico`, `.icon-btn`, `.link-btn`, `.pill`, the chip's `.chip*`
  look). Both apps include it. The admin app imports them from `@idp/kit`; its pages render pixel-identical
  (screenshots of Users and Groups compared before and after). The `idp-chip` component stays in the admin app
  (it links to admin routes). New in the kit: `.icon-btn.labeled` (the quiet row action with its words) and
  `.kit-page-title` (a page's one headline).
- **Groups.** Two routed sub-tabs, `/profile/groups/mine` ("Your groups", the default) and
  `/profile/groups/available`, under the page headline "Groups". Each is the admin's list: search field (text
  in the URL's `q`) and pager in the toolbar (10 a page at first; the admin keeps 25: `Paging` takes the first
  size from its caller), rows, "1–25 of N", empty states. Each group is a full chip: the
  group icon, the name with an "Expires …" and a "Requested" / "Extension requested" pill, the folders above it,
  the description or "no description". Apply, Request extension and Withdraw are quiet labelled icon buttons.
- **API.** `GET /api/me/groups` is paged and searched like `/available` (`q`, `after`, `limit`;
  `{items, next, total}`), server-side: the directory's object query already selects "groups the user is in"
  (`Member`), so a page costs the same one query as `/available`. Both lists' items gain `path`, the folders
  above the group from the root (id and name), every folder: being a member of a group, or reading it, is seeing
  where it lives (owner's call). Access rules and the admin API are unchanged.
- **Headlines.** My apps, Groups, Profile and Security each start with one page headline in one style; the
  kit's `idp-app-tiles` heading becomes optional (My apps passes none; the admin Overview keeps its own), the
  Profile card loses its "Profile" h2 (its Edit action stays in the card head), Security's cards keep their h2s.

## Impact

`backend/internal/{directory/requests.go,web/me_groups.go}` and tests; `frontend/projects/kit/src/{paging,pager,
app-tiles,index}.ts`, `kit/src/styles/{_lists,_base}.scss`, both apps' `styles.scss`, admin imports,
`profile/src/app/{groups,me-api,app.routes,apps,profile,security}.ts`; spec `profile` (Profile app, Profile
section, Own groups); docs/users, CHANGELOG.
