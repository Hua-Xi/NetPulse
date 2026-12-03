// SPDX-License-Identifier: GPL-3.0-only
package p2pdrop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

const MaxQueueFiles = 10

type QueuedFile struct {
	Name, Path, Problem string
	RemoveSource        bool
}

type QueueProgress struct {
	Active   bool     `json:"active"`
	Current  int      `json:"current"`
	Total    int      `json:"total"`
	Name     string   `json:"name"`
	Problems []string `json:"problems,omitempty"`
}

func cleanupQueuedFile(f QueuedFile) {
	if f.RemoveSource && f.Path != "" {
		os.Remove(f.Path)
		os.Remove(filepath.Dir(f.Path))
	}
}

func (s *Service) QueueFiles(address string, files []QueuedFile) error {
	if len(files) == 0 || len(files) > MaxQueueFiles {
		return errors.New("一次可选择 1 至 10 个文件")
	}
	if _, err := endpoint(address); err != nil {
		return err
	}
	s.mu.Lock()
	if s.server == nil || s.queue.Active {
		s.mu.Unlock()
		return errors.New("请先开启快传并等待当前文件队列结束")
	}
	ctx := s.ctx
	s.queue = QueueProgress{Active: true, Total: len(files)}
	s.mu.Unlock()
	go s.runQueue(ctx, address, slices.Clone(files))
	return nil
}

func (s *Service) runQueue(ctx context.Context, address string, files []QueuedFile) {
	defer func() {
		s.mu.Lock()
		if s.ctx == ctx {
			s.queue.Active = false
		}
		s.mu.Unlock()
	}()
	for i, file := range files {
		if ctx.Err() != nil {
			for _, pending := range files[i:] {
				cleanupQueuedFile(pending)
			}
			return
		}
		s.mu.Lock()
		if s.ctx == ctx {
			s.queue.Current, s.queue.Name = i+1, file.Name
		}
		s.mu.Unlock()
		if file.Problem != "" {
			s.queueProblem(ctx, file.Name, file.Problem)
			cleanupQueuedFile(file)
			continue
		}
		_, done, err := s.sendWithCompletion(ctx, address, file.Name, file.Path, "", file.RemoveSource)
		if err != nil {
			s.queueProblem(ctx, file.Name, err.Error())
			cleanupQueuedFile(file)
			continue
		}
		<-done
	}
}

func (s *Service) queueProblem(ctx context.Context, name, detail string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == ctx {
		s.queue.Problems = append(s.queue.Problems, fmt.Sprintf("%s · %s", name, detail))
	}
}
