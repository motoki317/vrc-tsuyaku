package chatbox

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
)

type recordedWrite struct {
	packet []byte
	at     time.Time
}

type recordingSocket struct {
	delay time.Duration
	err   error
	short bool

	// mu guards the record, which a Send on another goroutine can append to while the test reads it.
	mu     sync.Mutex
	writes []recordedWrite
	closed int
}

func (s *recordingSocket) Write(p []byte) (int, error) {
	time.Sleep(s.delay)
	s.mu.Lock()
	s.writes = append(s.writes, recordedWrite{bytes.Clone(p), time.Now()})
	s.mu.Unlock()
	if s.err != nil {
		return 0, s.err
	}
	if s.short {
		return len(p) - 1, nil
	}
	return len(p), nil
}

func (s *recordingSocket) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed++
	return nil
}

func (s *recordingSocket) recorded() ([]recordedWrite, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.writes), s.closed
}

func TestQueueBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := NewQueue(&recordingSocket{})
		defer q.Close()
		for range 2 {
			start := time.Now()
			for i := range 7 {
				if err := q.Send(t.Context(), "text"); err != nil {
					t.Fatal(err)
				}
				if got := time.Since(start); got != time.Duration(max(0, i-4))*time.Second {
					t.Fatal(i, got)
				}
			}
			time.Sleep(5 * time.Second)
		}
	})
}

func TestQueueConcurrentPages(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		socket := &recordingSocket{delay: 2 * time.Second}
		q := NewQueue(socket)
		defer q.Close()
		start := time.Now()
		done := make(chan error, 3)
		for _, page := range []string{"a", "b", "c"} {
			go func() { done <- q.Send(t.Context(), page) }()
			synctest.Wait()
		}
		for range 3 {
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		}
		writes, _ := socket.recorded()
		var pages []string
		for i, w := range writes {
			if got, want := w.at.Sub(start), 2*time.Second+time.Duration(i)*2*time.Second; got != want {
				t.Fatalf("write %d at %s, want %s", i, got, want)
			}
			pages = append(pages, decodePacket(t, w.packet))
		}
		slices.Sort(pages)
		if !slices.Equal(pages, []string{"a", "b", "c"}) {
			t.Fatal(pages)
		}
	})
}

func TestQueueCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		socket := &recordingSocket{}
		q := NewQueue(socket)
		defer q.Close()
		for range 5 {
			if err := q.Send(t.Context(), "first"); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- q.Send(ctx, "spacing wait") }()
		synctest.Wait()
		waiting, cancelWaiting := context.WithCancel(t.Context())
		other := make(chan error, 1)
		go func() { other <- q.Send(waiting, "waiting for turn") }()
		synctest.Wait()
		cancelWaiting()
		if err := <-other; !errors.Is(err, context.Canceled) {
			t.Fatalf("queued cancellation = %v", err)
		}
		time.Sleep(time.Second / 2)
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("spacing wait cancellation = %v", err)
		}
		if err := q.Send(ctx, "already canceled"); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		if writes, _ := socket.recorded(); len(writes) != 5 {
			t.Fatalf("sent %d pages after cancellation", len(writes))
		}
		if err := q.Send(t.Context(), "new"); err != nil {
			t.Fatal(err)
		}
		writes, _ := socket.recorded()
		if gap := writes[5].at.Sub(writes[0].at); gap != time.Second {
			t.Fatalf("cancellation reset the rate limit: %s", gap)
		}
	})
}

func TestQueueClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		socket := &recordingSocket{}
		q := NewQueue(socket)
		for range 5 {
			if err := q.Send(t.Context(), "first"); err != nil {
				t.Fatal(err)
			}
		}
		done := make(chan error, 2)
		for range 2 {
			go func() { done <- q.Send(t.Context(), "queued") }()
			synctest.Wait()
		}
		for range 2 {
			if err := q.Close(); err != nil {
				t.Fatal(err)
			}
		}
		for range 2 {
			if err := <-done; !errors.Is(err, net.ErrClosed) || errcode.Of(err) != errcode.ChatboxSend {
				t.Fatalf("close during Send = %v", err)
			}
		}
		if err := q.Send(t.Context(), "later"); !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Send after Close = %v", err)
		}
		if writes, closed := socket.recorded(); len(writes) != 5 || closed != 1 {
			t.Fatalf("writes = %d, closes = %d", len(writes), closed)
		}
	})
}

func TestQueueCloseActiveWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writer, reader := net.Pipe()
		defer reader.Close()
		q := NewQueue(writer)
		done := make(chan error, 1)
		go func() { done <- q.Send(t.Context(), "blocked write") }()
		synctest.Wait()
		if err := q.Close(); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, io.ErrClosedPipe) || errcode.Of(err) != errcode.ChatboxSend {
			t.Fatalf("closed write = %v", err)
		}
	})
}

func TestQueueWriteErrors(t *testing.T) {
	for _, short := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			wantErr := errors.New("write failed")
			socket := &recordingSocket{}
			q := NewQueue(socket)
			defer q.Close()
			if err := q.Send(t.Context(), "first"); err != nil {
				t.Fatal(err)
			}
			socket.err = wantErr
			if short {
				socket.err, socket.short, wantErr = nil, true, io.ErrShortWrite
			}
			if err := q.Send(t.Context(), "failed"); !errors.Is(err, wantErr) || errcode.Of(err) != errcode.ChatboxSend {
				t.Fatalf("write error = %v, want %v", err, wantErr)
			}
			if writes, _ := socket.recorded(); len(writes) != 2 {
				t.Fatalf("retried after a write error: %d writes", len(writes))
			}
			socket.err, socket.short = nil, false
			if err := q.Send(t.Context(), "later"); err != nil {
				t.Fatal(err)
			}
			writes, _ := socket.recorded()
			if gap := writes[2].at.Sub(writes[1].at); gap != 0 {
				t.Fatalf("failed write reset the rate limit: %s", gap)
			}
		})
	}
}

func TestQueueAddress(t *testing.T) {
	for _, address := range []string{"", "localhost:9000", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:65536"} {
		if q, err := New(address); err == nil {
			q.Close()
			t.Fatalf("accepted address %q", address)
		}
	}
}

func decodePacket(t *testing.T, packet []byte) string {
	t.Helper()
	if len(packet)%4 != 0 {
		t.Fatalf("unaligned packet length %d", len(packet))
	}
	readString := func() string {
		t.Helper()
		n := bytes.IndexByte(packet, 0)
		if n < 0 {
			t.Fatal("OSC string has no terminator")
		}
		text := string(packet[:n])
		size := (n + 4) &^ 3
		if size > len(packet) {
			t.Fatal("truncated OSC padding")
		}
		for _, b := range packet[n:size] {
			if b != 0 {
				t.Fatal("nonzero OSC padding")
			}
		}
		packet = packet[size:]
		return text
	}
	if got := readString(); got != "/chatbox/input" {
		t.Fatalf("OSC address = %q", got)
	}
	if got := readString(); got != ",sTF" {
		t.Fatalf("OSC type tags = %q", got)
	}
	text := readString()
	if len(packet) != 0 {
		t.Fatalf("unexpected OSC argument data: % x", packet)
	}
	return text
}

func TestQueueUDP(t *testing.T) {
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	q, err := New(listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	want := "[ja] こんにちは\n[en] Hello"
	if err := q.Send(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	if err := listener.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, 2048)
	n, _, err := listener.ReadFromUDP(packet)
	if err != nil {
		t.Fatal(err)
	}
	if got := decodePacket(t, packet[:n]); got != want {
		t.Fatalf("received %q, want %q", got, want)
	}
}

func TestQueueWithoutReceiver(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.LocalAddr().String()
	listener.Close()
	q, err := New(address)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	for i := range burst {
		if err := q.Send(t.Context(), "text"); err != nil {
			t.Fatalf("message %d while VRChat is closed: %v", i+1, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPartialDeadlines(t *testing.T) {
	for _, delay := range []time.Duration{0, 200 * time.Millisecond, time.Second} {
		synctest.Test(t, func(t *testing.T) {
			socket := &recordingSocket{delay: delay, err: io.ErrShortWrite}
			q := NewQueue(socket)
			start := time.Now()
			ctx := t.Context()
			if retry, err := q.TryPartial(ctx, "failed"); !retry.IsZero() || !errors.Is(err, io.ErrShortWrite) || errcode.Of(err) != errcode.ChatboxSend {
				t.Fatal(retry, err)
			}
			socket.delay, socket.err = 0, nil
			time.Sleep(10 * time.Millisecond)
			due := 2 * time.Second
			if retry, err := q.TryPartial(ctx, "early"); err != nil || retry.Sub(start) != due {
				t.Fatal(retry.Sub(start), err)
			}
			if err := q.Send(ctx, "final"); err != nil {
				t.Fatal(err)
			}
			if got := time.Since(start); got != delay+10*time.Millisecond {
				t.Fatal(got)
			}
			retry, err := q.TryPartial(ctx, "early")
			if err != nil || retry.Sub(start) != due {
				t.Fatal(retry, err)
			}
			time.Sleep(time.Until(retry))
			if retry, err := q.TryPartial(ctx, "ready"); err != nil || !retry.IsZero() {
				t.Fatal(retry, err)
			}
			if err := q.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := q.TryPartial(ctx, "closed"); !errors.Is(err, net.ErrClosed) {
				t.Fatal(err)
			}
			if writes, _ := socket.recorded(); len(writes) != 3 {
				t.Fatal(writes)
			}
		})
	}
}

func TestPartialNeverQueuesBehindFinal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		socket := &recordingSocket{delay: time.Second}
		q := NewQueue(socket)
		defer q.Close()
		start := time.Now()
		done := make(chan error, 1)
		go func() { done <- q.Send(t.Context(), "busy") }()
		synctest.Wait()
		if _, err := q.TryPartial(t.Context(), "draft"); err != nil || time.Since(start) != 0 {
			t.Fatal(err, time.Since(start))
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		if writes, _ := socket.recorded(); len(writes) != 1 {
			t.Fatal(writes)
		}
	})
}
