package site

import (
	"errors"
	"net"
	"strings"
)

// Update only the site from which the operator launched the measurement.
func (s *Store) UpdateAtGeneration(gen uint64, edit func(*Package) error) error {
	_, err := s.Update(func(p *Package) error {
		if gen != s.generation {
			return errors.New("现场已切换，请重新读取")
		}
		return edit(p)
	})
	return err
}

func UnicastMAC(s string) string {
	v, e := net.ParseMAC(s)
	if e != nil || len(v) != 6 || v[0]&1 != 0 || v.String() == "00:00:00:00:00:00" {
		return ""
	}
	return v.String()
}
func (d Device) SeenOnline() bool {
	switch strings.ToLower(d.State) {
	case "online", "up", "neighbor", "在线":
		return true
	}
	return false
}
