package database

import (
	"strings"
	"testing"
)

func TestOpenHidesTheURL(t *testing.T) {
	_, err := Open(t.Context(), "postgres://user:secret-password@db:notaport/app")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "secret-password") {
		t.Fatal("the error contains the password")
	}
}
