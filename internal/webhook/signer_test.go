package webhook

import "testing"

func TestSignatureDeterministic(t *testing.T) {
	got := Signature(
		"abc123",
		"2026-03-06T12:00:00Z",
		"evt_test",
		[]byte(`{"ok":true}`),
	)

	want := "bd86dc777c823526a2be6a77df7ebbf9310a8545b78390dddfa07cc1aed9d4ed"
	if got != want {
		t.Fatalf("unexpected signature: want %s, got %s", want, got)
	}
}
