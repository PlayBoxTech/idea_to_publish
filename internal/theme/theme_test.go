package theme

import "testing"

func TestDetectRuns(t *testing.T) {
	m := Detect()
	if m != Light && m != Dark {
		t.Fatalf("Detect() = %q", m)
	}
	t.Logf("this machine is in %s mode", m)
}
