package service

import (
	"context"
	"log"
	"maps"
	"sync"
	"time"
)

// 单个后台任务合并同一文章的阅读量。队列满时回退同步写入，不丢弃新阅读。
type articleViews struct {
	mu      sync.Mutex
	pending map[string]int64
	done    chan struct{}
	stop    chan struct{}
}

func (s *Service) StartArticleViews() {
	v := &s.views
	v.pending = make(map[string]int64)
	v.done = make(chan struct{})
	v.stop = make(chan struct{})
	go func() {
		defer close(v.done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				s.flushArticleViews(ctx)
				cancel()
			case <-v.stop:
				return
			}
		}
	}()
}

func (s *Service) StopArticleViews(ctx context.Context) {
	close(s.views.stop)
	select {
	case <-s.views.done:
		s.flushArticleViews(ctx)
	case <-ctx.Done():
		log.Print("等待阅读量写入超时")
	}
}

func (s *Service) recordArticleView(id string) {
	v := &s.views
	v.mu.Lock()
	if v.pending != nil && (len(v.pending) < 2048 || v.pending[id] > 0) {
		v.pending[id]++
		v.mu.Unlock()
		return
	}
	v.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.addArticleViews(ctx, id, 1); err != nil {
		log.Printf("阅读量写入失败: %v", err)
	}
}

func (s *Service) addArticleViews(ctx context.Context, id string, count int64) error {
	_, err := s.Repo.Exec(ctx, "UPDATE blogInfo SET VIEW_PAGE = COALESCE(VIEW_PAGE, 0) + ? WHERE GUID = ?", count, id)
	return err
}

func (s *Service) flushArticleViews(ctx context.Context) {
	v := &s.views
	v.mu.Lock()
	batch := maps.Clone(v.pending)
	v.mu.Unlock()
	for id, count := range batch {
		if ctx.Err() != nil {
			return
		}
		if err := s.addArticleViews(ctx, id, count); err != nil {
			log.Printf("文章 %s 阅读量写入失败: %v", id, err)
			continue
		}
		// 写入期间到达的新阅读留在下一批。失败的计数仍占用原槽位。
		v.mu.Lock()
		v.pending[id] -= count
		if v.pending[id] == 0 {
			delete(v.pending, id)
		}
		v.mu.Unlock()
	}
}
