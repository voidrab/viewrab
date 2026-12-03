package web

import (
	"io/fs"
	"strconv"
	"strings"
	"sync"
)

// store holds the program's files in memory, by path. On the web there is no
// file system: the files the user opens, the copies conversions write and,
// in a render worker, the files sent to it to render live here, and the
// program reads them as bytes, never through the os package.
type store struct {
	mu    sync.Mutex
	files map[string]stored
	next  int // the number of the next import, and of the next version
}

// stored is a file and its version, which changes each time it is written.
type stored struct {
	data    []byte
	version string
}

// files is the program's store.
var files = &store{}

// put stores data as a new file named name and returns its path, which no
// other file has: /files/n/name, n counting the files put.
func (s *store) put(name string, data []byte) string {
	s.mu.Lock()
	s.next++
	n := s.next
	s.mu.Unlock()
	name = strings.ReplaceAll(name, "/", "_")
	if name == "" {
		name = "document.pdf"
	}
	path := "/files/" + strconv.Itoa(n) + "/" + name
	s.write(path, data)
	return path
}

// write stores data as the file at path, replacing any file there with a new
// version.
func (s *store) write(path string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.files == nil {
		s.files = map[string]stored{}
	}
	s.next++
	s.files[path] = stored{data: data, version: strconv.Itoa(s.next)}
}

// read returns the bytes of the file at path and its version. The bytes are
// shared, and must not be changed. It fails with an error matching
// fs.ErrNotExist if there is no such file.
func (s *store) read(path string) (data []byte, version string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.files[path]
	if !ok {
		return nil, "", &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}
	return f.data, f.version, nil
}

// remove forgets the file at path, if there is one.
func (s *store) remove(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.files, path)
}

// ReadFile returns the bytes of the program's file at path, which the caller
// must not change. It fails with an error matching fs.ErrNotExist if there is
// no such file.
func ReadFile(path string) ([]byte, error) {
	data, _, err := files.read(path)
	return data, err
}

// WriteFile stores data as the program's file at path, replacing any file
// there. The store keeps data, which the caller must not change afterwards.
func WriteFile(path string, data []byte) { files.write(path, data) }
