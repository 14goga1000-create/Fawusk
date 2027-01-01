package rar

import (
	"errors"
	"io"
	"testing"
)

func TestRAR5AESFixturePayload(t *testing.T) {
	rc, err := OpenReader("../../testdata/encrypted/rar5_aes.rar", Options{Password: "FawuskTest123"})
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	h, err := rc.Next()
	if err != nil {
		t.Fatal(err)
	}
	if h.Name != "hello.txt" {
		t.Fatalf("name=%q", h.Name)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	want := "\ufeffhello fawusk rar5 aes fixture\n"
	if string(got) != want {
		t.Fatalf("got=%q want=%q", got, want)
	}
	rc2, err := OpenReader("../../testdata/encrypted/rar5_aes.rar", Options{Password: "bad"})
	if err != nil {
		t.Fatal(err)
	}
	defer rc2.Close()
	if _, err := rc2.Next(); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password err=%v want ErrWrongPassword", err)
	}
}
