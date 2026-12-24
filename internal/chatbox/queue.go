// Package chatbox sends original text and its translation to VRChat.
package chatbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"syscall"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
)

const (
	// https://docs.vrchat.com/docs/vrchat-202621
	burst           = 5
	refill          = 5 * time.Second / burst
	PartialInterval = 2 * time.Second
)

// Queue sends messages to one UDP destination.
type Queue struct {
	conn        io.WriteCloser
	turn        chan struct{}
	closed      chan struct{}
	fullAt      time.Time
	nextPartial time.Time
	closeOnce   sync.Once
	closeErr    error
}

// New opens a UDP socket for a numeric IP:port with a nonzero port.
// Opening the socket sends no DNS requests.
func New(address string) (*Queue, error) {
	addr, err := ParseAddress(address)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, net.UDPAddrFromAddrPort(addr))
	if err != nil {
		return nil, errcode.With(errcode.ChatboxSend, fmt.Errorf("open chatbox socket: %w", err))
	}
	return NewQueue(conn), nil
}

// ParseAddress validates a numeric IP:port with a nonzero port without opening a socket.
func ParseAddress(address string) (netip.AddrPort, error) {
	addr, err := netip.ParseAddrPort(address)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("chatbox address must be a numeric IP:port: %w", err)
	}
	if addr.Port() == 0 {
		return netip.AddrPort{}, errors.New("chatbox port must be nonzero")
	}
	return addr, nil
}

func NewQueue(conn io.WriteCloser) *Queue {
	return &Queue{conn: conn, turn: make(chan struct{}, 1), closed: make(chan struct{})}
}

// Concurrent calls cannot overlap writes.
// Cancellation stops a pending page, including while waiting behind another Send.
// Cancellation cannot interrupt an active UDP write, but Close can. Send leaves retries to the caller.
// A successful UDP write confirms only that the OS took the packet.
func (q *Queue) Send(ctx context.Context, page string) error {
	_, err := q.send(ctx, &page, false)
	return err
}

// TryPartial drops the page if another call holds the turn. When cooldown has
// not elapsed, it returns the earliest retry time so the caller can retry later
// if the revision is still current.
func (q *Queue) TryPartial(ctx context.Context, page string) (time.Time, error) {
	return q.send(ctx, &page, true)
}

func (q *Queue) Wait(ctx context.Context) error { _, err := q.send(ctx, nil, false); return err }

func (q *Queue) send(ctx context.Context, page *string, partial bool) (retry time.Time, err error) {
	defer func() {
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
			err = errcode.With(errcode.ChatboxSend, err)
		}
	}()
	if partial {
		select {
		case q.turn <- struct{}{}:
		default:
			return time.Time{}, nil
		}
	} else {
		select {
		case <-ctx.Done():
			return time.Time{}, ctx.Err()
		case <-q.closed:
			return time.Time{}, net.ErrClosed
		case q.turn <- struct{}{}:
		}
	}
	defer func() { <-q.turn }()
	if err := q.check(ctx); err != nil {
		return time.Time{}, err
	}
	due := q.fullAt.Add(-(burst - 1) * refill)
	if partial {
		if q.nextPartial.After(due) {
			due = q.nextPartial
		}
		if time.Now().Before(due) {
			return due, nil
		}
	} else if delay := time.Until(due); delay > 0 {
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return time.Time{}, ctx.Err()
		case <-q.closed:
			timer.Stop()
			return time.Time{}, net.ErrClosed
		case <-timer.C:
		}
	}
	if page == nil {
		return time.Time{}, nil
	}
	packet := encodePage(*page)
	if err := q.check(ctx); err != nil {
		return time.Time{}, err
	}
	if partial {
		q.nextPartial = time.Now().Add(PartialInterval)
	}
	now := time.Now()
	if q.fullAt.Before(now) {
		q.fullAt = now
	}
	q.fullAt = q.fullAt.Add(refill)
	n, err := q.conn.Write(packet)
	if errors.Is(err, syscall.ECONNREFUSED) {
		// Linux reports here that nothing received the previous packet, and does not send this one.
		n, err = q.conn.Write(packet)
	}
	if err == nil && n != len(packet) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("send chatbox page: %w", err)
	}
	return time.Time{}, nil
}

func (q *Queue) check(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-q.closed:
		return net.ErrClosed
	default:
		return nil
	}
}

// Close interrupts waiting Send calls and closes the socket to abort active UDP writes.
// Later Send calls fail. Repeated Close calls are safe.
func (q *Queue) Close() error {
	q.closeOnce.Do(func() {
		close(q.closed)
		q.closeErr = q.conn.Close()
	})
	return q.closeErr
}
