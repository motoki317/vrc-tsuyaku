package pipeline

import (
	"context"
	"sync"
)

// Speech that crosses an off/on cycle must not reach a later audience.
type Chatbox struct {
	mu       sync.Mutex
	session  uint64
	disabled bool
	cancel   context.CancelFunc
}

func (c *Chatbox) Set(on bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.disabled != on {
		return false
	}
	c.disabled = !on
	c.session++
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	return true
}

func (c *Chatbox) Enabled() bool { c.mu.Lock(); defer c.mu.Unlock(); return !c.disabled }

func (c *Chatbox) current() uint64 {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.session
}

func (c *Chatbox) withSession(ctx context.Context, session uint64, send func(context.Context)) bool {
	if c == nil {
		send(ctx)
		return true
	}
	c.mu.Lock()
	if c.disabled || c.session != session {
		c.mu.Unlock()
		return false
	}
	// The self flow serializes drafts and finals, so only one send can be pending.
	pending, cancel := context.WithCancel(ctx)
	c.cancel = cancel
	c.mu.Unlock()
	defer cancel()
	send(pending)
	return true
}
