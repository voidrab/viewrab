package web

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestStorePutGivesEachFileItsOwnPath(t *testing.T) {
	var s store
	a := s.put("a.pdf", []byte("one"))
	b := s.put("a.pdf", []byte("two"))
	if a == b {
		t.Fatalf("two files put under one name share the path %q", a)
	}
	for path, want := range map[string]string{a: "one", b: "two"} {
		data, _, err := s.read(path)
		if err != nil || string(data) != want {
			t.Errorf("read(%q) = %q, %v; want %q", path, data, err, want)
		}
	}
}

func TestStorePutCleansTheName(t *testing.T) {
	var s store
	for _, c := range []struct{ name, base string }{
		{"dir/x.pdf", "/dir_x.pdf"},
		{"", "/document.pdf"},
	} {
		if got := s.put(c.name, nil); !strings.HasPrefix(got, "/files/") || !strings.HasSuffix(got, c.base) || strings.Count(got, "/") != 3 {
			t.Errorf("put(%q) = %q, want /files/<n>%s", c.name, got, c.base)
		}
	}
}

func TestStoreWriteChangesTheVersion(t *testing.T) {
	var s store
	path := s.put("a.pdf", []byte("one"))
	_, v1, _ := s.read(path)
	s.write(path, []byte("two"))
	data, v2, err := s.read(path)
	if err != nil || string(data) != "two" {
		t.Fatalf("read after write = %q, %v; want two", data, err)
	}
	if v1 == v2 {
		t.Errorf("the version stayed %q across a write", v1)
	}
}

func TestStoreReadMissing(t *testing.T) {
	var s store
	path := s.put("a.pdf", nil)
	s.remove(path)
	if _, _, err := s.read(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("read of a removed file: err = %v, want fs.ErrNotExist", err)
	}
	s.remove(path) // removing again does nothing
}

func TestReadFileAndWriteFile(t *testing.T) {
	path := "/files/test/x.pdf"
	WriteFile(path, []byte("data"))
	t.Cleanup(func() { files.remove(path) })
	if got, err := ReadFile(path); err != nil || string(got) != "data" {
		t.Errorf("ReadFile = %q, %v; want data", got, err)
	}
}
