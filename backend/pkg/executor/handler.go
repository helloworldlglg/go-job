package executor

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"

	"github.com/qingfang/go-job/backend/pkg/protocol"
)

type LogFunc func(line string)

type HandlerFunc func(ctx context.Context, param protocol.TriggerParam, log LogFunc) (int, string)

type HandlerLifecycle struct {
	Init    func(context.Context) error
	Destroy func(context.Context) error
}

type HandlerRegistry struct {
	mu       sync.RWMutex
	handlers map[string]handlerEntry
}

type handlerEntry struct {
	handler     HandlerFunc
	lifecycle   HandlerLifecycle
	initialized bool
}

func NewHandlerRegistry() *HandlerRegistry {
	return &HandlerRegistry{handlers: map[string]handlerEntry{}}
}

func (r *HandlerRegistry) Register(name string, handler HandlerFunc) error {
	return r.RegisterWithLifecycle(name, handler, HandlerLifecycle{})
}

func (r *HandlerRegistry) RegisterOrReplace(name string, handler HandlerFunc) error {
	return r.register(name, handler, HandlerLifecycle{}, true)
}

func (r *HandlerRegistry) RegisterWithLifecycle(name string, handler HandlerFunc, lifecycle HandlerLifecycle) error {
	return r.register(name, handler, lifecycle, false)
}

func (r *HandlerRegistry) RegisterOrReplaceWithLifecycle(name string, handler HandlerFunc, lifecycle HandlerLifecycle) error {
	return r.register(name, handler, lifecycle, true)
}

func (r *HandlerRegistry) register(name string, handler HandlerFunc, lifecycle HandlerLifecycle, replace bool) error {
	name = NormalizeHandlerName(name)
	if name == "" {
		return fmt.Errorf("handler name is empty")
	}
	if handler == nil {
		return fmt.Errorf("handler %q is nil", name)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if !replace {
		if _, exists := r.handlers[name]; exists {
			return fmt.Errorf("xxl-job jobhandler[%s] naming conflicts.", name)
		}
	}
	r.handlers[name] = handlerEntry{handler: handler, lifecycle: lifecycle}
	return nil
}

func (r *HandlerRegistry) Load(name string) (HandlerFunc, bool) {
	if r == nil {
		return nil, false
	}
	name = NormalizeHandlerName(name)
	if name == "" {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.handlers[name]
	return entry.handler, ok
}

func (r *HandlerRegistry) Init(ctx context.Context, logger *slog.Logger) {
	r.runLifecycle(ctx, logger, true)
}

func (r *HandlerRegistry) Destroy(ctx context.Context, logger *slog.Logger) {
	r.runLifecycle(ctx, logger, false)
}

type lifecycleSnapshot struct {
	name      string
	lifecycle HandlerLifecycle
}

func (r *HandlerRegistry) runLifecycle(ctx context.Context, logger *slog.Logger, init bool) {
	if r == nil {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	snapshot := r.lifecycleSnapshot(init)
	for _, item := range snapshot {
		var err error
		if init {
			if item.lifecycle.Init == nil {
				continue
			}
			err = item.lifecycle.Init(ctx)
		} else {
			if item.lifecycle.Destroy == nil {
				continue
			}
			err = item.lifecycle.Destroy(ctx)
		}
		if err != nil {
			logger.Warn("executor handler lifecycle hook failed", "handler", item.name, "init", init, "err", err)
		}
	}
}

func (r *HandlerRegistry) lifecycleSnapshot(init bool) []lifecycleSnapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.handlers))
	for name := range r.handlers {
		names = append(names, name)
	}
	sort.Strings(names)
	if !init {
		for i, j := 0, len(names)-1; i < j; i, j = i+1, j-1 {
			names[i], names[j] = names[j], names[i]
		}
	}
	snapshot := make([]lifecycleSnapshot, 0, len(names))
	for _, name := range names {
		entry := r.handlers[name]
		if init {
			if entry.initialized {
				continue
			}
			entry.initialized = true
		} else {
			if !entry.initialized {
				continue
			}
			entry.initialized = false
		}
		r.handlers[name] = entry
		snapshot = append(snapshot, lifecycleSnapshot{name: name, lifecycle: entry.lifecycle})
	}
	return snapshot
}

func NormalizeHandlerName(name string) string {
	return strings.TrimSpace(name)
}
