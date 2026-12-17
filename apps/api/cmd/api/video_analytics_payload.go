package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const maxVideoAnalyticsPayloadBytes = 4 << 20

// validateVideoAnalyticsPayload checks the stable envelope and collection item
// shapes observed from the pinned engine. It deliberately does not coerce
// provider metrics or require optional fields that may vary by API permission.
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

	if raw, ok := result["topPerformers"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, errors.New("topPerformers must be an array when present")
		}
		for index, item := range items {
			var video map[string]json.RawMessage
			if err := json.Unmarshal(item, &video); err != nil || video == nil {
				return nil, fmt.Errorf("topPerformers[%d] must be an object", index)
			}
		}
	}

	if raw, ok := result["insights"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, errors.New("insights must be an array when present")
		}
		for index, item := range items {
			var insight string
			if err := json.Unmarshal(item, &insight); err != nil {
				return nil, fmt.Errorf("insights[%d] must be a string", index)
			}
		}
	}

	return payload, nil
}
