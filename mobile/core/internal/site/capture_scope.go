package site

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

// Only the app-private site.json has this fixed header. Raw snapshots, exports,
// and the public decoder stay on the desktop interchange schema.
const localScopeHeader = `{"_netpulseLocalCaptureScope":"`
const scopeSeparator = `",`

func captureScope(project Project, canonical []byte) string {
	id := strings.TrimSpace(project.ID)
	created := strings.TrimSpace(project.CreatedAt)
	// Mobile uses RFC 3339. Desktop also writes local wall-clock timestamps.
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05"} {
		if parsed, err := time.Parse(layout, created); err == nil && id != "" {
			// Keep untimed and zoned stamps distinct. The array safely frames arbitrary IDs.
			identity, _ := json.Marshal([]string{"netpulse.site/capture/1", id, layout, parsed.UTC().Format(time.RFC3339Nano)})
			key := sha256.Sum256(identity)
			return hex.EncodeToString(key[:])
		}
	}
	key := sha256.Sum256(canonical)
	return hex.EncodeToString(key[:])
}

func readCurrent(input io.Reader) (Package, string, error) {
	r := bufio.NewReader(input)
	header, _ := r.Peek(len(localScopeHeader))
	if string(header) != localScopeHeader {
		p, err := Decode(r) // Existing app-private files contained only the public package.
		return p, "", err
	}
	_, _ = r.Discard(len(localScopeHeader))
	var marker [sha256.Size*2 + len(scopeSeparator)]byte
	if _, err := io.ReadFull(r, marker[:]); err != nil {
		return Package{}, "", errors.New("本机现场标识不完整")
	}
	key := string(marker[:sha256.Size*2])
	if _, err := hex.DecodeString(key); err != nil || strings.ToLower(key) != key || string(marker[sha256.Size*2:]) != scopeSeparator {
		return Package{}, "", errors.New("本机现场标识无效")
	}
	// Decode counts only interchange bytes toward the original 16 MiB limit.
	p, err := Decode(io.MultiReader(strings.NewReader("{"), r))
	return p, key, err
}

// CaptureIdentity binds recordings to the current site and rejects stale writers
// after an import. The scope survives in-place edits and process restarts.
func (s *Store) CaptureIdentity() (scope string, generation uint64) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scope, s.generation
}
