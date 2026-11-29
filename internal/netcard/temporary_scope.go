package netcard

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// WithTemporary runs a single camera operation on the specified physical interface.
// Only the address added for this call is removed. A failed cleanup leaves the backup ID visible.
func (s *Service) WithTemporary(ctx context.Context, index int, id, target string, prefix int, confirmed bool, work func(context.Context) error) (err error) {
	if !confirmed || work == nil {
		return errors.New("请先确认临时添加辅助 IP")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	inv, err := s.Exec.Inspect(ctx)
	if err != nil {
		return err
	}
	physical := false
	for _, a := range inv.Adapters {
		if a.Index == index && a.ID == id && a.Wired {
			physical = true
		}
	}
	if !physical {
		return errors.New("请选择发现摄像头时使用的物理有线网卡")
	}
	var added Address
	b, err := s.changeLocked(ctx, Change{Mode: "temporary", Index: index, ID: id, Target: target, Prefix: prefix}, true, false, &added)
	if err != nil {
		return err
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		if e := s.Exec.Apply(cleanup, b.Adapter, Change{Mode: "removeAlias", Index: index, ID: id, Profile: Profile{Addresses: []Address{added}}}); e != nil {
			err = errors.Join(err, fmt.Errorf("临时地址 %s 未能撤销，请检查网卡。备份编号 %s：%w", added.IP, b.ID, e))
		}
	}()
	return work(ctx)
}
