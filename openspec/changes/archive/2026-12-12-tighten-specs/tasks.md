## 1. Tighten

- [x] 1.1 access-control, directory: split run-on requirements, drop rationale and an encoder detail
- [x] 1.2 signup, statistics: list outcomes and counted events, drop a redundant sentence, merge two duplicate scenarios
- [x] 1.3 oidc: drop rationale and repeated clauses, list settings, outcomes and answer order
- [x] 1.4 admin-api: keep shared statements in one requirement, split run-on requirements
- [x] 1.5 platform, theming: list settings refusals and page owners, accent rules in one home, one term for colour scheme
- [x] 1.6 authentication: keep repeated statements in one home, drop rationale and stale text, rename "Credential changes end other sign-ins"
- [x] 1.7 Check every touched requirement against the code; leave mismatches' meaning unchanged

## 2. Follow-up (not in this change)

- [x] 2.1 Mismatches recorded for a later change: signup *Sign-up email* (warning on every refused request vs. first per minute, `backend/internal/auth/signup.go`); admin-api *Sign-in policy administration* (code also refuses a change that makes the admin app's requirement unmeetable, `backend/internal/web/admin_policy.go`); oidc *Sign-in for authorization* (unmeetable check "before any other check" vs. after the parameter checks, `backend/internal/oidc/authorize.go`); authentication *Confirm code before enrolment* (5-minute limit vs. any mail code accepted in the flow, `backend/internal/auth/enrol.go`)
- [x] 2.2 profile and admin-ui not tightened here: concurrent i18n changes touch them
