# Quality Guidelines

> Code quality standards for backend development.

---

## Overview

<!--
Document your project's quality standards here.

Questions to answer:
- What patterns are forbidden?
- What linting rules do you enforce?
- What are your testing requirements?
- What code review standards apply?
-->

(To be filled by the team)

---

## Forbidden Patterns

<!-- Patterns that should never be used and why -->

(To be filled by the team)

---

## Required Patterns

<!-- Patterns that must always be used -->

(To be filled by the team)

---

## Testing Requirements

<!-- What level of testing is expected -->

(To be filled by the team)

---

## Code Review Checklist

<!-- What reviewers should check -->

(To be filled by the team)

## Scenario: Codex PermissionRequest Remote Approval

### 1. Scope / Trigger
- Trigger: Codex hook handlers that turn a `PermissionRequest` payload into an approval decision returned on stdout.
- Applies to `agent-notify/internal/codexhooks`, `internal/state`, `internal/notify`, and setup/config code that enables the feature.

### 2. Signatures
- CLI hook command: `agent-notify handle-codex-hook`
- Handler signature: `Handle(ctx, cfg, statePath, approvalPath, logPath, stdin, stdout) error`
- Approval response helpers: `WritePermissionAllow(w, reason)` and `WritePermissionDeny(w, reason)`
- Temporary callback route: `GET /agent-notify/approval?id=<id>&token=<token>&action=approve|deny`

### 3. Contracts
- Input hook event must be Codex `hook_event_name == "PermissionRequest"` before remote approval is considered.
- Remote approval only starts when `interactive.codex.permission_approval.enabled`, Codex Feishu channel, and `permission_required` event are enabled.
- Approval URLs carry a random request id and one-time token; the token is not persisted.
- Successful output to Codex is JSON with `hookSpecificOutput.hookEventName`, `permissionDecision`, and optional `permissionDecisionReason`.

### 4. Validation & Error Matrix
- Invalid approval id/token -> HTTP 403.
- Invalid action -> HTTP 400.
- Expired or already resolved approval -> HTTP 409.
- Callback startup, approval store, or Feishu send failure -> write Codex deny JSON.
- Approval timeout -> do not approve; default behavior is deny unless explicitly configured as noop.

### 5. Good/Base/Bad Cases
- Good: Feishu button resolves a pending request once, hook consumes it, stdout contains allow or deny JSON.
- Base: Remote approval disabled, handler uses the existing one-way notification dispatch path.
- Bad: Do not wait for Feishu replies in `Stop` hooks or non-approval events.

### 6. Tests Required
- Response helper tests assert exact JSON field names and decisions.
- Approval store tests cover resolve, consume, expiry, and replay protection.
- Callback tests cover approve/deny URL behavior and replay rejection.
- Setup tests cover enabling remote approval and saving `callback_base_url`.

### 7. Wrong vs Correct
#### Wrong
```go
// Silent failure can leave the permission decision ambiguous.
return state.AppendLog(logPath, "send approval card failed")
```

#### Correct
```go
_ = state.AppendLog(logPath, "send approval card failed")
return WritePermissionDeny(stdout, "remote approval failed")
```
