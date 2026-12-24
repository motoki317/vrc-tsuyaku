package audio

import (
	"testing"

	"github.com/moutend/go-wca/pkg/wca"
)

func TestMicrophoneWithoutName(t *testing.T) {
	if got := friendlyName(wca.PROPVARIANT{}, "endpoint"); got != "endpoint" {
		t.Fatalf("name = %q", got)
	}
}
