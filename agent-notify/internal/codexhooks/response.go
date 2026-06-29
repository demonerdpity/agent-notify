package codexhooks

import (
	"encoding/json"
	"io"
)

type permissionDecisionResponse struct {
	HookSpecificOutput permissionHookOutput `json:"hookSpecificOutput"`
}

type permissionHookOutput struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision"`
	PermissionDecisionReason string `json:"permissionDecisionReason,omitempty"`
}

func WritePermissionAllow(w io.Writer, reason string) error {
	return writePermissionDecision(w, "allow", reason)
}

func WritePermissionDeny(w io.Writer, reason string) error {
	return writePermissionDecision(w, "deny", reason)
}

func writePermissionDecision(w io.Writer, decision, reason string) error {
	resp := permissionDecisionResponse{
		HookSpecificOutput: permissionHookOutput{
			HookEventName:            "PermissionRequest",
			PermissionDecision:       decision,
			PermissionDecisionReason: reason,
		},
	}
	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	_, err = w.Write(append(data, '\n'))
	return err
}
