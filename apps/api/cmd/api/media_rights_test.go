package main

import (
	"encoding/json"
	"testing"
)

func TestAutonomousMediaRightsVerified(t *testing.T) {
	tests := []struct {
		name string
		payload string
		allowAI bool
		wantVerified bool
	}{
		{
			name: "verified Pexels stock",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"stock","mediaType":"image","provider":"pexels","externalId":"123","sourceUrl":"https://www.pexels.com/photo/123","creator":"Creator","license":"Pexels License (free commercial use, no attribution required)"}]}}`,
			wantVerified: true,
		},
		{
			name: "verified Pixabay stock",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"stock","mediaType":"image","provider":"pixabay","externalId":"456","sourceUrl":"https://pixabay.com/photos/456","creator":"Creator","license":"Pixabay Content License (free commercial use)"}]}}`,
			wantVerified: true,
		},
		{
			name: "AI-generated requires explicit channel consent",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"ai_generated","mediaType":"image","provider":"OpenAI","model":"image-model-v1"}]}}`,
			wantVerified: false,
		},
		{
			name: "AI-generated with consent and model provenance",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"ai_generated","mediaType":"image","provider":"Gemini","model":"gemini-image-v1"}]}}`,
			allowAI: true,
			wantVerified: true,
		},
		{
			name: "simulated assets are blocked",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"simulated","mediaType":"image"}]}}`,
			allowAI: true,
			wantVerified: false,
		},
		{
			name: "stock requires HTTPS",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"stock","mediaType":"image","provider":"pexels","externalId":"123","sourceUrl":"http://www.pexels.com/photo/123","creator":"Creator","license":"Pexels License"}]}}`,
			wantVerified: false,
		},
		{
			name: "stock requires recognized license",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"stock","mediaType":"image","provider":"pexels","externalId":"123","sourceUrl":"https://www.pexels.com/photo/123","creator":"Creator","license":"unknown"}]}}`,
			wantVerified: false,
		},
		{
			name: "stock source host must match provider",
			payload: `{"mediaProvenance":{"visualAssetCount":1,"assets":[{"origin":"stock","mediaType":"image","provider":"pexels","externalId":"123","sourceUrl":"https://example.com/photo/123","creator":"Creator","license":"Pexels License"}]}}`,
			wantVerified: false,
		},
		{
			name: "asset count mismatch",
			payload: `{"mediaProvenance":{"visualAssetCount":2,"assets":[{"origin":"stock","mediaType":"image","provider":"pexels","externalId":"123","sourceUrl":"https://www.pexels.com/photo/123","creator":"Creator","license":"Pexels License"}]}}`,
			wantVerified: false,
		},
		{
			name: "missing provenance",
			payload: `{"status":"ready"}`,
			wantVerified: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			verified, _ := autonomousMediaRightsVerified(json.RawMessage(test.payload), test.allowAI)
			if verified != test.wantVerified {
				t.Fatalf("verified=%v, want %v", verified, test.wantVerified)
			}
		})
	}
}
