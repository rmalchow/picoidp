## 1. Shared head and admin wrapper

- [x] 1.1 `kit-page-head` takes the headline and its actions in the title row; rows have a minimum height
- [x] 1.2 `idp-page-head` projects the crumbs, the headline, the subtitle and the tabs
- [x] 1.3 Top-bar search (`live-search.ts`): no magnifier in the markup; a layered rule cannot hide the icon's own unlayered host display

## 2. Admin pages

- [x] 2.1 Lists (`object-list.ts`): breadcrumb "Directory", "New" in the actions slot, the count in the subtitle
- [x] 2.2 Object (`object-pane.ts`): parts at the top level, actions menu in the actions slot, client's display name in the subtitle
- [x] 2.3 Overview and search: subtitle row kept, condition inside it
- [x] 2.4 Folder Children and approvals: heading and pager share the toolbar, pager last

## 3. Specs

- [x] 3.1 MODIFIED admin-ui "Directory browser": minimum height, actions in the headline
- [x] 3.2 MODIFIED shared-ui "The page head and the pager are shared": actions slot, minimum height
