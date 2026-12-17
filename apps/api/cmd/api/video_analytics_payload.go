package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const maxVideoAnalyticsPayloadBytes = 4 << 20

// validateVideoAnalyticsPayload checks the stable envelope used by the pinned
// engine without inventing or coercing provider metrics. The original JSON is
// returned unchanged so callers retain fields introduced by future versions.
func validateVideoAnalyticsPayload(payload []byte) ([]byte, error) {
	if len(payload) == 0 || len(payload) > maxVideoAnalyticsPayloadBytes {
		return nil, fmt.Errorf("video analytics payload size must be between 1 byte and %d bytes", maxVideoAnalyticsPayloadBytes)
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()

	var envelope map[string]json.RawMessage
	if err := decoder.Decode(&envelope); err != nil {
		return nil, fmt.Errorf("decode video analytics envelope: %w", err)
	}
	if envelope == nil {
		return nil, errors.New("video analytics envelope must be a JSON object")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return nil, errors.New("video analytics payload contains trailing JSON")
		}
		return nil, fmt.Errorf("decode trailing video analytics data: %w", err)
	}

	resultRaw, ok := envelope["result"]
	if !ok || len(resultRaw) == 0 || bytes.Equal(bytes.TrimSpace(resultRaw), []byte("null")) {
		return nil, errors.New("video analytics result is required")
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(resultRaw, &result); err != nil || result == nil {
		return nil, errors.New("video analytics result must be a JSON object")
	}

	if raw, ok := result["totalVideos"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		var count json.Number
		if err := json.Unmarshal(raw, &count); err != nil {
			return nil, errors.New("totalVideos must be a non-negative integer")
		}
		value, err := count.Int64()
		if err != nil || value < 0 {
			return nil, errors.New("totalVideos must be a non-negative integer")
		}
	}

	for _, field := range []string{"topPerformers", "insights"} {
		if raw, ok := result[field]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			var items []json.RawMessage
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, fmt.Errorf("%s must be an array when present", field)
			}
		}
	}

	return payload, nil
}
