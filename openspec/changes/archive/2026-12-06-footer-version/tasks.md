## 1. Footer version

- [x] 1.1 `web.Deps.Version` from `main.version`; `version` in `GET /api/me` and `GET /api/session`
- [x] 1.2 `<idp-footer [version]>`: "PicoIDP <version>" first; both apps pass it
- [x] 1.3 Tests: the two responses carry the version; the footer starts with it
