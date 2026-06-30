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

## Scenario: Linux Isolated Acceptance and Feishu 1/2/3 Approval UX

### 1. Scope / Trigger
- Trigger: acceptance work that validates agent-notify from a clean Linux environment, or implementation work that changes Codex approval choices shown in Feishu.
- Applies to setup/config code, Codex hooks, Feishu sender cards, approval callback handling, and any validation scripts.

### 2. Signatures
- Isolated environment variables: `HOME`, `USERPROFILE`, `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`, `GOPATH`, `GOMODCACHE`, `GOCACHE`, `NPM_CONFIG_CACHE`, `NPM_CONFIG_PREFIX`.
- Feishu approval choices:
  - `1` / approve / 同意.
  - `2` / deny / 不同意.
  - `3` / instruction / 发表新的指导.

### 3. Contracts
- Go toolchains used for acceptance must be installed under the run root, not `/usr/local/go`, and must be SHA256-verified before extraction.
- Real user directories must be checked with before/after manifests; `stat` alone is insufficient.
- Feishu CLI storage must be verified because `hellolib/client-tools` may use config files or system keyring depending on platform.
- Codex binary source must be explicit: isolated install, read-only host dependency, or blocked/skipped with reason.
- Option 1 and option 2 should be one-click actions from the Feishu card. Option 3 must collect user instruction text before resolving.

### 4. Validation & Error Matrix
- Missing Go checksum -> do not run acceptance.
- Manifest diff in real HOME/cache/keyring -> acceptance fails unless the diff is explained and unrelated.
- Unknown Feishu credential storage location -> do not run real Feishu credential binding on the host.
- Codex schema cannot express instruction -> option 3 must degrade to a verified deny-with-reason path or remain blocked.

### 5. Good/Base/Bad Cases
- Good: all config/cache/build/approval state lives under the run root; deleting the run root reverts the acceptance run.
- Base: option 1 emits verified allow, option 2 emits verified deny, option 3 emits verified instruction behavior.
- Bad: writing Feishu credentials into the real system keyring during an isolated run.

### 6. Tests Required
- Manifest generation and comparison commands in the acceptance plan.
- Unit tests for choice 1/2/3 mapping after implementation.
- Card rendering tests for complete payload context and instruction entry affordance.
- Callback tests for instruction submission, replay, expiry, invalid token, and timeout.

### 7. Wrong vs Correct
#### Wrong
```bash
curl -L "$GO_URL" -o go.tar.gz
tar -C "$RUN_ROOT/tools" -xzf go.tar.gz
```

#### Correct
```bash
curl -L "$GO_URL" -o "$RUN_ROOT/artifacts/$GO_TARBALL"
printf '%s  %s\n' "$GO_SHA256" "$RUN_ROOT/artifacts/$GO_TARBALL" | sha256sum -c -
tar -C "$RUN_ROOT/tools" -xzf "$RUN_ROOT/artifacts/$GO_TARBALL"
```
