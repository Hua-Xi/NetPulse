package auditlog

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"netpulse/internal/storage"
	"time"
)

type Event struct {
	At      string `json:"at"`
	Kind    string `json:"kind"`
	Summary string `json:"summary"`
	OK      bool   `json:"ok"`
}

var kinds = map[string]string{"nic": "修改网卡配置", "nic-rollback": "还原网卡配置", "heal": "执行网络修复", "switch": "向交换机发送写命令", "poe": "重启端口 PoE 供电", "camera": "批量设置摄像头", "camera-sadp-network": "海康 SDK 网络改参", "camera-reset-receipt": "确认海康设备的密码重置回执"}

func Record(ctx context.Context, db *storage.Store, kind string, ok bool) error {
	label, valid := kinds[kind]
	if !valid {
		return errors.New("未知操作类别")
	}
	var key [12]byte
	if _, e := rand.Read(key[:]); e != nil {
		return e
	}
	now := time.Now().UTC()
	id := now.Format("20060102T150405.000000000") + "-" + hex.EncodeToString(key[:])
	return db.PutDocument(ctx, "operation-log", id, Event{now.Format(time.RFC3339Nano), kind, label, ok})
}
func List(ctx context.Context, db *storage.Store) ([]Event, error) {
	keys, e := db.DocumentNames(ctx, "operation-log")
	if e != nil {
		return nil, e
	}
	out := []Event{}
	for i := len(keys) - 1; i >= 0 && len(out) < 1000; i-- {
		var v Event
		if e = db.Document(ctx, "operation-log", keys[i], &v); e != nil {
			return nil, e
		}
		if s, ok := kinds[v.Kind]; ok {
			v.Summary = s
			out = append(out, v)
		}
	}
	return out, nil
}
