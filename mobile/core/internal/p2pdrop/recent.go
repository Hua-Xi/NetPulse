// SPDX-License-Identifier: GPL-3.0-only
package p2pdrop

import (
	"context"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type RecentPeer struct {
	Name    string `json:"name"`
	OS      string `json:"os"`
	Address string `json:"address"`
}

const recentLimit = 6

func readRecent(dir string) []RecentPeer {
	data, err := os.ReadFile(filepath.Join(dir, "recent.json"))
	if err != nil || len(data) > 16384 {
		return nil
	}
	var rows []RecentPeer
	if json.Unmarshal(data, &rows) != nil {
		return nil
	}
	seen := map[string]bool{}
	rows = slices.DeleteFunc(rows, func(row RecentPeer) bool {
		_, err := endpoint(row.Address)
		if err != nil || seen[row.Address] {
			return true
		}
		seen[row.Address] = true
		return false
	})
	return rows[:min(len(rows), recentLimit)]
}

func (s *Service) saveRecentLocked() error {
	data, err := json.Marshal(s.recent)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(s.dir, ".recent-")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), filepath.Join(s.dir, "recent.json"))
}

func (s *Service) remember(generation context.Context, peer Peer, address string) {
	raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(address), "http://"))
	target, err := netip.ParseAddrPort(raw)
	if err != nil {
		return
	}
	address = target.String()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil || s.ctx != generation {
		return
	}
	rows := slices.DeleteFunc(s.recent, func(old RecentPeer) bool { return old.Address == address })
	rows = append([]RecentPeer{{peer.Name, peer.OS, address}}, rows...)
	s.recent = rows[:min(len(rows), recentLimit)]
	_ = s.saveRecentLocked()
}

func (s *Service) Forget(address string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := slices.Clone(s.recent)
	s.recent = slices.DeleteFunc(s.recent, func(row RecentPeer) bool { return row.Address == address })
	if len(s.recent) == len(old) {
		return nil
	}
	if err := s.saveRecentLocked(); err != nil {
		s.recent = old
		return err
	}
	return nil
}
