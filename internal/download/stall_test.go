package download

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/motoki317/vrc-tsuyaku/internal/errcode"
)

func TestDownloadStall(t *testing.T) {
	body := []byte("model sent one byte at a time")
	for _, tc := range []struct {
		name string
		sent int
	}{
		{"slow server", len(body)},
		{"stalled server", len(body) / 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m, err := New(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				// Loopback sockets would keep the synthetic clock from advancing.
				client, server := net.Pipe()
				defer client.Close()
				defer server.Close()
				m.client.Transport.(*http.Transport).DialTLSContext = func(context.Context, string, string) (net.Conn, error) { return client, nil }
				defer m.client.CloseIdleConnections()
				go func() {
					request := make([]byte, 4096)
					if _, err := server.Read(request); err != nil {
						return
					}
					fmt.Fprintf(server, "HTTP/1.1 200 OK\r\nContent-Length: %d\r\n\r\n", len(body))
					for _, b := range body[:tc.sent] {
						time.Sleep(stallTimeout - time.Second)
						if _, err := server.Write([]byte{b}); err != nil {
							return
						}
					}
				}()
				a := fixture(body)
				a.Sources[0].URL = "https://example.invalid/model"
				started := time.Now()
				err = m.install(t.Context(), a, nil)
				if tc.sent == len(body) {
					if err != nil {
						t.Fatalf("a slow download ended after %s: %v", time.Since(started), err)
					}
					return
				}
				if errcode.Of(err) != errcode.DownloadHTTP || !strings.Contains(err.Error(), "sent no data for 1m0s") {
					t.Fatalf("stalled download: %v (%s)", err, errcode.Of(err))
				}
				assertClean(t, m)
			})
		})
	}
}
