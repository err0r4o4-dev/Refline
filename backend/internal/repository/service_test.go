package repository

import "testing"

func TestCursorPosition(t *testing.T) {
	want := position{installation: 42, page: 3, offset: 99}
	if got, err := parsePosition(want.String()); err != nil || got != want {
		t.Fatalf("position = %+v, %v", got, err)
	}
	for _, value := range []string{"1", "1.1", "1.0.0", "-1.1.0", "1.1.100", "1.1.-1", "1.1.0x", "01.1.0", "1.1.0.0", "99999999999999999999.1.0"} {
		if _, err := parsePosition(value); err == nil {
			t.Errorf("cursor %q accepted", value)
		}
	}
}
