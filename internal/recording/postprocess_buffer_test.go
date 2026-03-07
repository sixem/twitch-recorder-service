package recording

import "testing"

func TestTailBufferKeepsLastBytes(t *testing.T) {
	buf := newTailBuffer(8)

	if _, err := buf.Write([]byte("abc")); err != nil {
		t.Fatalf("write first chunk: %v", err)
	}
	if _, err := buf.Write([]byte("defghij")); err != nil {
		t.Fatalf("write second chunk: %v", err)
	}

	if got, want := buf.String(), "cdefghij"; got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if !buf.Truncated() {
		t.Fatalf("expected truncated=true")
	}
}

func TestTailBufferNoTruncationForSmallOutput(t *testing.T) {
	buf := newTailBuffer(16)

	if _, err := buf.Write([]byte("hello")); err != nil {
		t.Fatalf("write: %v", err)
	}

	if got, want := buf.String(), "hello"; got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if buf.Truncated() {
		t.Fatalf("expected truncated=false")
	}
}
