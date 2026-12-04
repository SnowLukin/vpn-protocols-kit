package loghistory

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/xtls/libxray/logmask"
	commonlog "github.com/xtls/xray-core/common/log"
)

type recordSink interface {
	writeRecord([]byte) error
	State() State
	Close() error
}

// queued is an event waiting for the writer goroutine. The mask runs there and
// not in the Xray goroutine that logs: it costs tens of microseconds per line.
type queued struct {
	event Event
	// data is set for our own records (drop markers), which need no mask.
	data []byte
	size int64
}

type Handler struct {
	mu         sync.Mutex
	config     Config
	mask       *logmask.Mask
	sink       recordSink
	overhead   int64
	queue      []queued
	pending    int64
	dropped    uint64
	closing    bool
	failed     bool
	wake       chan struct{}
	done       chan struct{}
	closeError error
}

func pendingLimit(policy Policy) int64 {
	if policy.MaxPendingBytes == 0 {
		return DefaultPolicy().MaxPendingBytes
	}
	return policy.MaxPendingBytes
}

func newHandler(config Config, sink recordSink, mask *logmask.Mask) *Handler {
	h := &Handler{config: config, mask: mask, sink: sink, wake: make(chan struct{}, 1), done: make(chan struct{})}
	// The pending budget counts an event before it is masked and encoded:
	// record metadata plus the raw text, which the mask changes little.
	empty, _ := encode(config, Event{Level: "warning"})
	h.overhead = int64(len(empty))
	go h.run()
	return h
}

func (h *Handler) Handle(message commonlog.Message) {
	h.mu.Lock()
	isStopped := h.closing || h.failed
	h.mu.Unlock()
	if isStopped {
		return
	}
	event := Event{Timestamp: time.Now(), Level: "info"}
	switch message := message.(type) {
	case *commonlog.GeneralMessage:
		event.Level = strings.ToLower(message.Severity.String())
		if text, ok := message.Content.(string); ok {
			event.Message = text
		} else {
			event.Message = fmt.Sprint(message.Content)
		}
	default:
		event.Message = message.String()
	}
	// The same limit encode applies: an oversized event becomes a short
	// record with its own time and level, not a queue overflow.
	if int64(len(event.Message)) > min(h.config.Policy.MaxSegmentBytes, pendingLimit(h.config.Policy)) {
		event.Message = omittedEvent
	}
	size := h.overhead + int64(len(event.Message))
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closing || h.failed {
		return
	}
	if h.dropped > 0 {
		marker, _ := encode(h.config, Event{Timestamp: time.Now(), Level: "warning", Kind: "dropped", Message: fmt.Sprintf("%d log events dropped: pending byte limit", h.dropped)})
		if int64(len(marker)) <= pendingLimit(h.config.Policy)-h.pending {
			h.queue = append(h.queue, queued{data: marker, size: int64(len(marker))})
			h.pending += int64(len(marker))
			h.dropped = 0
		}
	}
	if size > pendingLimit(h.config.Policy)-h.pending {
		if h.dropped < ^uint64(0) {
			h.dropped++
		}
	} else {
		h.queue = append(h.queue, queued{event: event, size: size})
		h.pending += size
	}
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

func (h *Handler) run() {
	defer close(h.done)
	for {
		<-h.wake
		for {
			h.mu.Lock()
			var item queued
			if len(h.queue) > 0 {
				item = h.queue[0]
				h.queue[0] = queued{}
				h.queue = h.queue[1:]
			} else if h.dropped > 0 {
				item.data, _ = encode(h.config, Event{Timestamp: time.Now(), Level: "warning", Kind: "dropped", Message: fmt.Sprintf("%d log events dropped: pending byte limit", h.dropped)})
				item.size = int64(len(item.data))
				h.dropped = 0
				h.pending += item.size
			} else if h.closing {
				h.mu.Unlock()
				h.closeError = h.sink.Close()
				return
			} else {
				h.mu.Unlock()
				break
			}
			h.mu.Unlock()
			data := item.data
			var err error
			if data == nil {
				item.event.Message = h.mask.Apply(item.event.Message)
				data, err = encode(h.config, item.event)
			}
			if err == nil {
				err = h.sink.writeRecord(data)
			}
			h.mu.Lock()
			h.pending -= item.size
			if err != nil {
				h.failed = true
				h.queue = nil
				h.pending = 0
				h.dropped = 0
				h.closeError = err
				h.mu.Unlock()
				_ = h.sink.Close()
				return
			}
			h.mu.Unlock()
		}
	}
}

func (h *Handler) Close() error {
	h.mu.Lock()
	h.closing = true
	select {
	case h.wake <- struct{}{}:
	default:
	}
	h.mu.Unlock()
	<-h.done
	return h.closeError
}

func (h *Handler) State() State { return h.sink.State() }

func (h *Handler) finished() bool {
	select {
	case <-h.done:
		return true
	default:
		return false
	}
}
