package main

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

type mediaProvenanceAsset struct {
	Origin     string `json:"origin"`
	MediaType  string `json:"mediaType"`
	Provider   string `json:"provider"`
	ExternalID string `json:"externalId"`
	SourceURL  string `json:"sourceUrl"`
	Creator    string `json:"creator"`
	License    string `json:"license"`
	Model      string `json:"model"`
}

func autonomousMediaRightsVerified(raw json.RawMessage, allowAIGenerated bool) (bool, string) {
	var bundle struct {
		MediaProvenance struct {
			Assets []mediaProvenanceAsset `json:"assets"`
			VisualAssetCount int `json:"visualAssetCount"`
		} `json:"mediaProvenance"`
	}
	if !json.Valid(raw) || json.Unmarshal(raw, &bundle) != nil {
		return false, "media provenance tidak tersedia atau formatnya tidak valid"
	}
	assets := bundle.MediaProvenance.Assets
	if len(assets) == 0 || bundle.MediaProvenance.VisualAssetCount < 1 {
		return false, "media provenance kosong; sumber hak penggunaan aset tidak dapat diverifikasi"
	}
	imageCount := 0
	for index, asset := range assets {
		origin := strings.ToLower(strings.TrimSpace(asset.Origin))
		mediaType := strings.ToLower(strings.TrimSpace(asset.MediaType))
		if mediaType == "image" {
			imageCount++
		} else if mediaType != "video" {
			return false, "jenis media tidak dikenal pada provenance asset"
		}
		switch origin {
		case "stock":
			provider := strings.ToLower(strings.TrimSpace(asset.Provider))
			if provider != "pexels" && provider != "pixabay" {
				return false, "provider stock tidak termasuk allowlist pada asset " + strings.TrimSpace(asset.ExternalID)
			}
			if strings.TrimSpace(asset.ExternalID) == "" || strings.TrimSpace(asset.Creator) == "" {
				return false, "identitas asset stock atau creator tidak lengkap"
			}
			parsed, err := url.Parse(strings.TrimSpace(asset.SourceURL))
			if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
				return false, "source URL asset stock harus HTTPS"
			}
			host := strings.ToLower(parsed.Hostname())
			if (provider == "pexels" && host != "pexels.com" && !strings.HasSuffix(host, ".pexels.com")) ||
				(provider == "pixabay" && host != "pixabay.com" && !strings.HasSuffix(host, ".pixabay.com")) {
				return false, "domain source URL tidak cocok dengan provider stock"
			}
			license := strings.ToLower(strings.TrimSpace(asset.License))
			if provider == "pexels" && !strings.HasPrefix(license, "pexels license") {
				return false, "lisensi asset Pexels tidak dapat diverifikasi"
			}
			if provider == "pixabay" && !strings.HasPrefix(license, "pixabay content license") {
				return false, "lisensi asset Pixabay tidak dapat diverifikasi"
			}
		case "ai_generated":
			if !allowAIGenerated {
				return false, "aset AI-generated diblokir; aktifkan persetujuan terms AI media pada policy channel setelah meninjau ketentuan provider"
			}
			provider := strings.ToLower(strings.TrimSpace(asset.Provider))
			if provider != "openai" && provider != "gemini" && provider != "replicate" {
				return false, "provider AI-generated tidak dikenal pada asset " + strconv.Itoa(index+1)
			}
			if strings.TrimSpace(asset.Model) == "" {
				return false, "model AI-generated tidak tercatat"
			}
		default:
			return false, "asset simulasi atau origin media tidak dikenal tidak boleh dipublikasikan"
		}
	}
	if imageCount != bundle.MediaProvenance.VisualAssetCount {
		return false, "jumlah visual asset tidak cocok dengan daftar provenance"
	}
	return true, ""
}

