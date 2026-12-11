package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jfreymuth/pulse/proto"
	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
)

func TestUnavailableMicrophoneCode(t *testing.T) {
	t.Setenv("PULSE_SERVER", "unix:"+filepath.Join(t.TempDir(), "absent.sock"))
	t.Setenv("PULSE_COOKIE", filepath.Join(t.TempDir(), "absent"))
	err := Microphone("synthetic-source").Capture(t.Context(), func([]float32) error {
		t.Fatal("unexpected audio")
		return nil
	})
	if errcode.Of(err) != errcode.MicrophoneUnavailable {
		t.Fatalf("unavailable microphone: %v (%s)", err, errcode.Of(err))
	}
}

func TestMicrophoneCaptureSetupCode(t *testing.T) {
	for _, failure := range []string{"open", "start", "consumer"} {
		t.Run(failure, func(t *testing.T) {
			cause := errors.New("device disappeared")
			packets := newPulsePackets(errors.New("stream ended"))
			if err := packets.push([]float32{0}); err != nil {
				t.Fatal(err)
			}
			request := func(args proto.RequestArgs, reply proto.Reply) error {
				switch args := args.(type) {
				case *proto.GetSourceInfo:
					*reply.(*proto.GetSourceInfoReply) = proto.GetSourceInfoReply{SourceIndex: 123, MonitorSourceIndex: proto.Undefined}
				case *proto.CreateRecordStream:
					if failure == "open" {
						return cause
					}
					*reply.(*proto.CreateRecordStreamReply) = proto.CreateRecordStreamReply{SampleSpec: args.SampleSpec}
				case *proto.CorkRecordStream:
					if failure == "start" {
						return cause
					}
				default:
					t.Fatalf("unexpected request: %T", args)
				}
				return nil
			}
			err := (microphone{id: "synthetic-source"}).capturePulse(t.Context(), request, packets, func([]float32) error { return cause })
			want := errcode.MicrophoneUnavailable
			if failure == "consumer" {
				want = errcode.Unknown
			}
			if !errors.Is(err, cause) || errcode.Of(err) != want {
				t.Fatalf("capture error: %v (%s), want %s", err, errcode.Of(err), want)
			}
		})
	}
}

func TestPulsePackets(t *testing.T) {
	p := newPulsePackets(errors.New("capture stream ended"))
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, math.Float32bits(-0.5))
	binary.LittleEndian.PutUint32(b[4:], math.Float32bits(0.25))
	p.receive(&proto.DataPacket{Data: b})
	clear(b)
	samples := p.take()
	if len(samples) != 2 || samples[0] != -0.5 || samples[1] != 0.25 {
		t.Fatalf("samples must own a decoded copy: %v", samples)
	}
	for _, message := range []any{&proto.RecordStreamKilled{}, &proto.Overflow{}, &proto.DataPacket{Data: []byte{1}}, io.ErrUnexpectedEOF} {
		p := newPulsePackets(errors.New("capture stream ended"))
		p.receive(message)
		select {
		case <-p.failures:
		default:
			t.Fatalf("no error for %T", message)
		}
	}
}

func TestPulseTransportFailure(t *testing.T) {
	for _, write := range []bool{false, true} {
		a, b := net.Pipe()
		_ = b.Close()
		p := newPulsePackets(errors.New("capture stream ended"))
		conn := &pulseConn{Conn: a, fail: p.fail}
		var err error
		if write {
			_, err = conn.Write([]byte{1})
		} else {
			_, err = conn.Read(make([]byte, 1))
		}
		_ = a.Close()
		select {
		case got := <-p.failures:
			if err == nil || !errors.Is(got, err) {
				t.Fatalf("transport error = %v, returned %v", got, err)
			}
		default:
			t.Fatal("transport failure was not reported")
		}
	}
}

func listenFakePulse(t *testing.T) net.Listener {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pulse.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv("PULSE_SERVER", "unix:"+path)
	return listener
}

func TestPulseCookieErrors(t *testing.T) {
	listenFakePulse(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "cookie")
	t.Setenv("PULSE_COOKIE", path)
	for _, size := range []int{0, 255, 257} {
		if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := Microphones(t.Context())
		want := fmt.Sprintf("PulseAudio cookie is %d bytes; want 256", size)
		if err == nil || err.Error() != want {
			t.Errorf("size %d: got %v, want %q", size, err, want)
		}
	}
	t.Setenv("PULSE_COOKIE", dir)
	_, err := Microphones(t.Context())
	if !errors.Is(err, syscall.EISDIR) || !strings.Contains(err.Error(), "read PulseAudio cookie") {
		t.Errorf("directory: want cookie read error wrapping EISDIR, got %v", err)
	}
}

func TestPulseCancellationDuringSetup(t *testing.T) {
	for _, name := range []string{"missing", "present"} {
		t.Run(name, func(t *testing.T) {
			listener := listenFakePulse(t)
			path := filepath.Join(t.TempDir(), "cookie")
			t.Setenv("PULSE_COOKIE", path)
			if name == "present" {
				if err := os.WriteFile(path, bytes.Repeat([]byte{0x42}, 256), 0600); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			closed := make(chan struct{})
			go func() {
				defer close(closed)
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				// Wait for the authentication request, then cancel without replying.
				if _, err := conn.Read(make([]byte, 1024)); err != nil {
					t.Errorf("did not receive authentication request: %v", err)
				}
				cancel()
				_, _ = io.Copy(io.Discard, conn)
			}()
			_, closeConnection, err := connectPulse(ctx, func(any) {})
			if err == nil {
				closeConnection()
				t.Fatal("setup succeeded without an authentication reply")
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				t.Fatal("authentication stalled until the test deadline")
			}
			if !strings.Contains(err.Error(), "authenticate to PulseAudio") {
				t.Errorf("expected authentication failure, got %v", err)
			}
			select {
			case <-closed:
			case <-time.After(time.Second):
				t.Fatal("cancelled setup left its connection open")
			}
		})
	}
}

func TestPulseRejectsRemoteServer(t *testing.T) {
	t.Setenv("PULSE_SERVER", "tcp:example.com:4713")
	if _, _, err := connectPulse(t.Context(), func(any) {}); err == nil {
		t.Fatal("accepted a remote audio server")
	}
}
