package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

func (s *server) getChannelStrategy(w http.ResponseWriter, r *http.Request) {
	channel, err := s.channelEngineWorkspace(r, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channel.Status == "archived" || channel.WorkspaceStatus != "ready" || channel.WorkspaceID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "workspace engine channel belum siap")
		return
	}
	dashboard, err := s.engine.getWorkspaceDashboard(r.Context(), channel.WorkspaceID)
	if err != nil {
		writeError(w, http.StatusBadGateway, "gagal mengambil strategi channel")
		return
	}
	var payload struct {
		ChannelStrategy json.RawMessage `json:"channelStrategy"`
	}
	if err := json.Unmarshal(dashboard, &payload); err != nil {
		writeError(w, http.StatusBadGateway, "format strategi engine tidak valid")
		return
	}
	if len(payload.ChannelStrategy) == 0 || string(payload.ChannelStrategy) == "null" {
		payload.ChannelStrategy = json.RawMessage("{}")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload.ChannelStrategy)
}

func (s *server) saveChannelStrategy(w http.ResponseWriter, r *http.Request) {
	channel, err := s.channelEngineWorkspace(r, r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "channel tidak ditemukan")
		return
	}
	if channel.Status == "archived" || channel.WorkspaceStatus != "ready" || channel.WorkspaceID == "" || s.engine == nil || !s.engine.enabled() {
		writeError(w, http.StatusConflict, "workspace engine channel belum siap")
		return
	}
	var strategy map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&strategy); err != nil {
		writeError(w, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	objective := strings.TrimSpace(stringValue(strategy, "objective"))
	audience := strings.TrimSpace(stringValue(strategy, "audience"))
	if objective == "" || len([]rune(objective)) > 1000 || audience == "" || len([]rune(audience)) > 500 {
		writeError(w, http.StatusBadRequest, "objective wajib diisi (maks. 1000 karakter) dan audience wajib diisi (maks. 500 karakter)")
		return
	}
	pillars, ok := strategy["contentPillars"].([]any)
	if !ok || len(pillars) == 0 || len(pillars) > 8 {
		writeError(w, http.StatusBadRequest, "contentPillars wajib berisi 1 sampai 8 pilar")
		return
	}
	for index, item := range pillars {
		pillar, valid := item.(string)
		pillar = strings.TrimSpace(pillar)
		if !valid || pillar == "" || len([]rune(pillar)) > 100 {
			writeError(w, http.StatusBadRequest, "setiap content pillar harus berupa teks 1 sampai 100 karakter")
			return
		}
		pillars[index] = pillar
	}
	strategy["objective"] = objective
	strategy["audience"] = audience

	numericDefaults := map[string]float64{"cadencePerWeek": 1, "videosPerRun": 1, "targetWindowDays": 28}
	numericRanges := map[string][2]float64{
		"cadencePerWeek": {1, 7},
		"videosPerRun": {1, 5},
		"targetWindowDays": {7, 365},
	}
	for key, fallback := range numericDefaults {
		value, exists := strategy[key]
		if !exists {
			strategy[key] = fallback
			continue
		}
		number, valid := value.(float64)
		bounds := numericRanges[key]
		if !valid || number != float64(int(number)) || number < bounds[0] || number > bounds[1] {
			writeError(w, http.StatusBadRequest, key+" berada di luar rentang yang diizinkan")
			return
		}
	}
	enumDefaults := map[string]string{
		"defaultFormat": "explainer",
		"defaultLength": "medium",
		"primaryKpi": "views",
	}
	enumAllowed := map[string]map[string]bool{
		"defaultFormat": {"explainer": true, "tutorial": true, "list": true, "review": true, "story": true},
		"defaultLength": {"short": true, "medium": true, "long": true},
		"primaryKpi": {"views": true, "watch_hours": true, "subscribers": true, "engagement": true, "revenue": true},
	}
	for key, fallback := range enumDefaults {
		value, exists := strategy[key]
		if !exists {
			strategy[key] = fallback
			continue
		}
		option, valid := value.(string)
		option = strings.TrimSpace(option)
		if !valid || !enumAllowed[key][option] {
			writeError(w, http.StatusBadRequest, key+" tidak dikenal")
			return
		}
		strategy[key] = option
	}
	// Strategy is saved as configuration only. Autonomous operator start is intentionally
	// not exposed because it could dispatch internally outside the platform Master gate.
	strategy["status"] = "draft"
	result, err := s.engine.saveWorkspaceChannelStrategy(r.Context(), channel.WorkspaceID, strategy)
	if err != nil {
		writeError(w, http.StatusBadRequest, "engine menolak konfigurasi strategi channel")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(result)
}
