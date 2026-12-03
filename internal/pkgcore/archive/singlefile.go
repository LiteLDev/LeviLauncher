package archive

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
)

// SingleFileSource is an archive of one file held in memory, such as the
// lip.toml of a local package file (protocol/package.md, "Local paths").
type SingleFileSource struct {
	key     string
	content []byte
}

// NewSingleFileSource returns the archive whose only file is key, holding
// content.
func NewSingleFileSource(key string, content []byte) *SingleFileSource {
	return &SingleFileSource{key: key, content: content}
}

// OpenLocalPackageFile opens a local package file: the archive whose only
// file is lip.toml, holding the bytes of the file at path, read once.
func OpenLocalPackageFile(path string) (*SingleFileSource, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, &UnavailableError{
				Message: "There is no file or directory " + path + ". Check the path; a relative path" +
					" is relative to the current directory.",
				Err: err,
			}
		}
		return nil, &UnavailableError{Message: "Could not read the local file " + path + ".", Err: err}
	}
	return NewSingleFileSource(PackageFileName, content), nil
}

func (s *SingleFileSource) Keys() []string { return []string{s.key} }

func (s *SingleFileSource) Open(key string) (io.ReadCloser, error) {
	if key != s.key {
		return nil, &fs.PathError{Op: "open", Path: key,
			Err: errors.New("the archive has no such file; it holds only " + s.key)}
	}
	return io.NopCloser(bytes.NewReader(s.content)), nil
}

func (s *SingleFileSource) Size(key string) (int64, bool) {
	if key != s.key {
		return 0, false
	}
	return int64(len(s.content)), true
}
