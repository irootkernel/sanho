package markers_test

import (
	"bytes"
	"testing"

	"github.com/irootkernel/sanho/internal/domain/markers"
)

func TestDeployScanAtMaxScanSizeBoundary(t *testing.T) {
	t.Parallel()

	const markerBlock = "\n<<<<<<< ours\nours\n=======\ntheirs\n>>>>>>> theirs\n"

	tests := []struct {
		name  string
		build func() []byte
		want  markers.Result
	}{
		{
			name: "clean max-size content",
			build: func() []byte {
				return bytes.Repeat([]byte("a"), markers.MaxScanSize)
			},
			want: markers.Result{Binary: false, HasMarkers: false},
		},
		{
			name: "markers at the end of max-size content",
			build: func() []byte {
				buf := bytes.Repeat([]byte("a"), markers.MaxScanSize)
				copy(buf[len(buf)-len(markerBlock):], markerBlock)
				return buf
			},
			want: markers.Result{Binary: false, HasMarkers: true},
		},
		{
			name: "NUL at last byte of sniff window suppresses markers",
			build: func() []byte {
				buf := bytes.Repeat([]byte("a"), markers.MaxScanSize)
				buf[markers.BinarySniffSize-1] = 0
				copy(buf[len(buf)-len(markerBlock):], markerBlock)
				return buf
			},
			want: markers.Result{Binary: true, HasMarkers: false},
		},
		{
			name: "NUL past sniff window does not suppress markers",
			build: func() []byte {
				buf := bytes.Repeat([]byte("a"), markers.MaxScanSize)
				buf[markers.BinarySniffSize] = 0
				copy(buf[len(buf)-len(markerBlock):], markerBlock)
				return buf
			},
			want: markers.Result{Binary: false, HasMarkers: true},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			buf := tc.build()
			if len(buf) != markers.MaxScanSize {
				t.Fatalf("len(buf) = %d, want MaxScanSize (%d)", len(buf), markers.MaxScanSize)
			}
			if got := markers.Scan(buf); got != tc.want {
				t.Fatalf("Scan(MaxScanSize) = %+v, want %+v", got, tc.want)
			}
		})
	}
}
