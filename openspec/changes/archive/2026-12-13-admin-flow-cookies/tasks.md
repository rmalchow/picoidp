## 1. Bounded admin flow cookies

- [x] 1.1 Return bounded by `auth.MaxFlowReturn`, else `/admin/`
- [x] 1.2 `expireAdminFlows`: all but the newest earlier flow cookie expired; `m` in the sealed flow
- [x] 1.3 `TestAdminFlowCookiesBounded`
- [x] 1.4 Spec delta `admin-api`
