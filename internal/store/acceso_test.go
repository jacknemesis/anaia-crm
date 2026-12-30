package store

import "testing"

func TestValidarPIN(t *testing.T) {
	for _, p := range []string{"", "2580", "12345", "123456789", "12a456", "111111", "123456", "987654", "00000000"} {
		if ValidarPIN(p) == nil {
			t.Errorf("%q no debería aceptarse", p)
		}
	}
	for _, p := range []string{"258046", "90317264", "112233", "135791"} {
		if err := ValidarPIN(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
}
