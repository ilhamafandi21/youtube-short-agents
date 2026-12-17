package main

import (
	"encoding/json"
	"testing"
)

func TestAutonomousContentPublishable(t *testing.T) {
	tests := []struct {
		name string
		raw string
		approved, factCheck bool
		unverified int
		wantErr bool
	}{
		{"approved and sourced", `{"status":"ready","review_status":"approved","script":{"factCheckRequired":false,"unverifiedClaimCount":0}}`, true, false, 0, false},
		{"needs review", `{"status":"ready","review_status":"needs_review","script":{"factCheckRequired":false,"unverifiedClaimCount":0}}`, false, false, 0, false},
		{"fact check required", `{"status":"ready","review_status":"approved","script":{"factCheckRequired":true,"unverifiedClaimCount":1}}`, true, true, 1, false},
		{"camel status", `{"status":"ready","reviewStatus":"approved","script":{"factCheckRequired":false,"unverifiedClaimCount":0}}`, true, false, 0, false},
		{"simulated assets", `{"status":"simulated","review_status":"approved","assets":{"finalVideo":{"simulated":true}},"script":{"factCheckRequired":false,"unverifiedClaimCount":0}}`, false, false, 0, false},
		{"missing production status", `{"review_status":"approved","script":{"factCheckRequired":false,"unverifiedClaimCount":0}}`, false, false, 0, false},
		{"invalid json", `{"review_status":`, false, false, 0, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			approved, factCheck, unverified, err := autonomousContentPublishable(json.RawMessage(test.raw))
			if (err != nil) != test.wantErr || approved != test.approved || factCheck != test.factCheck || unverified != test.unverified {
				t.Fatalf("got (%v,%v,%d,%v), want (%v,%v,%d,error=%v)", approved, factCheck, unverified, err, test.approved, test.factCheck, test.unverified, test.wantErr)
			}
		})
	}
}
