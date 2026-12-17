package main

import (
	"strings"
	"testing"
)

func TestValidateVideoAnalyticsPayload(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		wantErr bool
	}{
		{name: "valid engine response", payload: `{"success":true,"result":{"totalVideos":12,"topPerformers":[{"title":"Short A","views":100}],"insights":["Views are increasing"]}}`},
		{name: "valid partial response", payload: `{"result":{"topPerformers":[]}}`},
		{name: "valid empty insights", payload: `{"result":{"insights":[]}}`},
		{name: "invalid json", payload: `{"result":`, wantErr: true},
		{name: "missing result", payload: `{"success":true}`, wantErr: true},
		{name: "result must be object", payload: `{"result":[]}`, wantErr: true},
		{name: "negative total videos", payload: `{"result":{"totalVideos":-1}}`, wantErr: true},
		{name: "fractional total videos", payload: `{"result":{"totalVideos":1.5}}`, wantErr: true},
		{name: "top performers must be array", payload: `{"result":{"topPerformers":{}}}`, wantErr: true},
		{name: "top performer must be object", payload: `{"result":{"topPerformers":[null]}}`, wantErr: true},
		{name: "top performer must not be scalar", payload: `{"result":{"topPerformers":["video"]}}`, wantErr: true},
		{name: "insights must be array", payload: `{"result":{"insights":"text"}}`, wantErr: true},
		{name: "insight must be string", payload: `{"result":{"insights":[{"text":"unexpected"}]}}`, wantErr: true},
		{name: "trailing json rejected", payload: `{"result":{}} {"result":{}}`, wantErr: true},
		{name: "payload size bounded", payload: `{"result":{"insights":"` + strings.Repeat("x", maxVideoAnalyticsPayloadBytes) + `"}}`, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := validateVideoAnalyticsPayload([]byte(tt.payload))
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateVideoAnalyticsPayload() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && string(got) != tt.payload {
				t.Fatalf("payload changed during validation: got %q want %q", got, tt.payload)
			}
		})
	}
}
