package netcard

import (
	"context"
	"errors"
)

func (s *Service) SaveOffice(ctx context.Context, index int, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.guard.status.State == "pending" {
		return errors.New("请先完成当前变更确认")
	}
	inv, e := s.Exec.Inspect(ctx)
	if e != nil {
		return e
	}
	for _, a := range inv.Adapters {
		if a.Index == index && a.ID == id && id != "" && a.IPv4 {
			return s.Store.PutDocument(ctx, "office-network", id, a)
		}
	}
	return errors.New("网卡已变化，请刷新")
}
