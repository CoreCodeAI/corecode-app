package sessioncapture

import "testing"

func TestClaudeCodeSessionID(t *testing.T) {
	t.Parallel()
	const session = "0f8fad5b-d9cb-469f-a165-70867728950e"
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "structured user id",
			body: `{"metadata":{"user_id":"{\"device_id\":\"ab12\",\"account_uuid\":\"\",\"session_id\":\"` + session + `\"}"}}`,
			want: session,
		},
		{
			name: "legacy user id",
			body: `{"metadata":{"user_id":"user_9f86d081884c7d65_account_6ba7b810-9dad-11d1-80b4-00c04fd430c8_session_` + session + `"}}`,
			want: session,
		},
		{
			name: "upper case uuid is normalized",
			body: `{"metadata":{"user_id":"user_x_account__session_0F8FAD5B-D9CB-469F-A165-70867728950E"}}`,
			want: session,
		},
		{
			name: "plain end user id",
			body: `{"metadata":{"user_id":"customer-42"}}`,
		},
		{
			name: "session suffix without claude code prefix",
			body: `{"metadata":{"user_id":"tenant_session_` + session + `"}}`,
		},
		{
			name: "structured session is not a uuid",
			body: `{"metadata":{"user_id":"{\"session_id\":\"abc\"}"}}`,
		},
		{
			name: "user id is not a string",
			body: `{"metadata":{"user_id":{"session_id":"` + session + `"}}}`,
		},
		{
			name: "no metadata",
			body: `{"messages":[{"role":"user","content":"hi"}]}`,
		},
		{
			name: "invalid json",
			body: `{"metadata":`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := claudeCodeSessionID([]byte(test.body)); got != test.want {
				t.Fatalf("claudeCodeSessionID() = %q, want %q", got, test.want)
			}
		})
	}
}
