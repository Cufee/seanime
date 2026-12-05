package torrent

import (
	"fmt"
	"net/url"
	hibiketorrent "seanime/internal/extension/hibike/torrent"
	"strings"
)

// SynthesizeMagnetLink builds a magnet URI from a valid v1 BitTorrent infoHash (40-char hex or 32-char base32).
func SynthesizeMagnetLink(infoHash string, name string) string {
	hash := strings.TrimSpace(infoHash)
	if !isValidInfoHash(hash) {
		return ""
	}
	magnet := "magnet:?xt=urn:btih:" + strings.ToLower(hash)
	if trimmedName := strings.TrimSpace(name); trimmedName != "" {
		magnet += "&dn=" + url.QueryEscape(trimmedName)
	}
	return magnet
}

func isValidInfoHash(hash string) bool {
	if len(hash) == 40 {
		for i := 0; i < len(hash); i++ {
			c := hash[i]
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
				return false
			}
		}
		return true
	}
	if len(hash) == 32 {
		for i := 0; i < len(hash); i++ {
			c := hash[i]
			if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '2' && c <= '7')) {
				return false
			}
		}
		return true
	}
	return false
}

func (r *Repository) ResolveMagnetLink(t *hibiketorrent.AnimeTorrent) (string, error) {
	if t == nil {
		return "", fmt.Errorf("torrent not provided")
	}

	if strings.HasPrefix(strings.ToLower(t.MagnetLink), "magnet:?") {
		return t.MagnetLink, nil
	}

	if strings.HasPrefix(strings.ToLower(t.Link), "magnet:?") {
		return t.Link, nil
	}

	providerExtension, ok := r.GetAnimeProviderExtension(t.Provider)
	if !ok {
		if fallback := SynthesizeMagnetLink(t.InfoHash, t.Name); fallback != "" {
			return fallback, nil
		}
		return "", fmt.Errorf("provider extension not found")
	}

	magnet, err := providerExtension.GetProvider().GetTorrentMagnetLink(t)
	if err != nil {
		if fallback := SynthesizeMagnetLink(t.InfoHash, t.Name); fallback != "" {
			if r.logger != nil {
				r.logger.Warn().Err(err).Str("provider", t.Provider).Str("infoHash", t.InfoHash).Msg("torrent: Magnet scrape failed, falling back to infoHash magnet URI")
			}
			return fallback, nil
		}
		return "", err
	}

	if magnet == "" {
		if fallback := SynthesizeMagnetLink(t.InfoHash, t.Name); fallback != "" {
			return fallback, nil
		}
		return "", fmt.Errorf("magnet link not found")
	}

	return magnet, nil
}
