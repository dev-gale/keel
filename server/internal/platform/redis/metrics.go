package redis

import (
	"context"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"keel/server/internal/platform/observability"
)

type metricsHook struct{ metrics *observability.Metrics }

func NewMetricsHook(metrics *observability.Metrics) goredis.Hook { return metricsHook{metrics} }

func (h metricsHook) DialHook(next goredis.DialHook) goredis.DialHook { return next }

func (h metricsHook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		op := operation(cmd)
		if op == "" {
			return next(ctx, cmd)
		}
		start := time.Now()
		err := next(ctx, cmd)
		h.metrics.ObserveRedis(op, 1, time.Since(start))
		return err
	}
}

func (h metricsHook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		var access, version, issue int
		for _, cmd := range cmds {
			switch operation(cmd) {
			case "access.lookup":
				access++
			case "sv.check":
				version++
			case "session.issue":
				issue++
			}
		}
		if access+version+issue == 0 {
			return next(ctx, cmds)
		}
		start := time.Now()
		err := next(ctx, cmds)
		elapsed := time.Since(start)
		if access > 0 {
			h.metrics.ObserveRedis("access.lookup", access, elapsed)
		}
		if version > 0 {
			h.metrics.ObserveRedis("sv.check", version, elapsed)
		}
		if issue > 0 {
			h.metrics.ObserveRedis("session.issue", issue, elapsed)
		}
		return err
	}
}

func operation(cmd goredis.Cmder) string {
	args := cmd.Args()
	switch cmd.Name() {
	case "get", "mget", "exists":
		if len(args) > 1 {
			key, _ := args[1].(string)
			switch {
			case strings.HasPrefix(key, "auth:access:"), strings.HasPrefix(key, "auth:revoked:"):
				return "access.lookup"
			case strings.HasPrefix(key, "sv:"):
				return "sv.check"
			}
		}
	case "eval", "evalsha":
		if len(args) > 3 {
			key, _ := args[3].(string)
			if strings.HasPrefix(key, "auth:access:") {
				return "session.issue"
			}
		}
	}
	return ""
}
