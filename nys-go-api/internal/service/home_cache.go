package service

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nys-go-api/internal/cache"
	"nys-go-api/internal/model"
)

// 只存公共首页数据。版本与数据分开，旧请求即使在失效后才写回，也不能污染新版本。
const homeVersionKey = "home:v1:version"

type homeCache struct {
	sidebar, latest, cards, cover sync.Mutex
	initVersion                   sync.Mutex
	dirty                         atomic.Bool
}

func (s *Service) invalidateHome() {
	if s.Cache == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	version, err := randomURLSafeValue(16)
	if err == nil {
		err = s.Cache.Set(ctx, homeVersionKey, version, 24*time.Hour)
	}
	s.home.dirty.Store(err != nil)
	if err != nil {
		log.Printf("首页缓存失效失败，暂时直接查库: %v", err)
	}
}

func (s *Service) homeVersion(ctx context.Context) string {
	if s.Cache == nil {
		return ""
	}
	version, err := s.Cache.Get(ctx, homeVersionKey)
	if errors.Is(err, cache.ErrNotFound) || s.home.dirty.Load() {
		s.home.initVersion.Lock()
		defer s.home.initVersion.Unlock()
		version, err = s.Cache.Get(ctx, homeVersionKey)
		if err == nil && !s.home.dirty.Load() {
			return version
		}
		// 新实例或 Redis 已淘汰版本时，不复用先前代次。
		s.invalidateHome()
		if s.home.dirty.Load() {
			return ""
		}
		version, err = s.Cache.Get(ctx, homeVersionKey)
	}
	if err != nil {
		return ""
	}
	return version
}

func cachedHome[T any](s *Service, ctx context.Context, lock *sync.Mutex, name string, ttl time.Duration, load func() model.Result) model.Result {
	version := s.homeVersion(ctx)
	if version == "" {
		return load()
	}
	// 固定数量的键，避免内存缓存因每次修改生成新键而持续增长。
	key := "home:v1:data:" + name
	read := func() (model.Result, bool) {
		value, err := s.Cache.Get(ctx, key)
		storedVersion, raw, ok := strings.Cut(value, "\n")
		if err != nil || !ok || storedVersion != version || raw == "null" || !json.Valid([]byte(raw)) {
			return model.Result{}, false
		}
		var data T
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		if dec.Decode(&data) != nil {
			return model.Result{}, false
		}
		return model.Success(data), true
	}
	if hit, ok := read(); ok {
		return hit
	}
	// 同一进程中仅首个未命中的请求执行查询，其他请求等待后复用结果。
	lock.Lock()
	defer lock.Unlock()
	if ctx.Err() != nil {
		return model.Failure("请求已取消")
	}
	version = s.homeVersion(ctx)
	if version == "" {
		return load()
	}
	if hit, ok := read(); ok {
		return hit
	}
	result := load()
	if !result.IsError && result.Result != nil {
		if raw, err := json.Marshal(result.Result); err == nil {
			_ = s.Cache.Set(ctx, key, version+"\n"+string(raw), ttl)
		}
	}
	return result
}
