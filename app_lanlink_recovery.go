// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"encoding/base64"
	"errors"

	"netpulse/internal/lanlink"
)

type LinkRecoverySelection struct {
	Vendor      string `json:"vendor"`
	VendorLabel string `json:"vendorLabel,omitempty"`
	Source      string `json:"source"`
	Kind        string `json:"kind"`
	IP          string `json:"ip"`
	Serial      string `json:"serial"`
	Payload     string `json:"payload"`
}

func (a *App) ShareRecoveryLANLink(file LinkRecoverySelection, origin, peer, pin string) error {
	maximum := lanlink.MaxRecoveryImage
	if file.Kind == "xml" {
		maximum = lanlink.MaxRecoveryXML
	}
	if len(file.Payload) == 0 || len(file.Payload) > base64.StdEncoding.EncodedLen(maximum) {
		return errors.New("原厂材料为空或超过大小上限")
	}
	data, e := base64.StdEncoding.DecodeString(file.Payload)
	if e != nil {
		return errors.New("原厂材料编码无效")
	}
	defer clear(data)
	a.link.mu.Lock()
	defer a.link.mu.Unlock()
	if a.link.receiver == nil {
		return errors.New("请先在手机直连中配对工程宝")
	}
	who := lanlink.RecoveryOrigin{Vendor: file.Vendor, VendorLabel: file.VendorLabel, Source: file.Source, IP: file.IP, Serial: file.Serial}
	return a.link.receiver.PublishRecovery(file.Kind, who, data, origin, peer, pin)
}

func (a *App) RevokeRecoveryLANLink() {
	a.link.mu.Lock()
	defer a.link.mu.Unlock()
	if a.link.receiver != nil {
		a.link.receiver.RevokeRecovery()
	}
}
