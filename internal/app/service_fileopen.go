package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/liteldev/LeviLauncher/internal/launch"
	"github.com/liteldev/LeviLauncher/internal/resimport"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const fileOpenEvent = "content-files.open"

var FileOpens = &FileOpenService{}

type FileOpenService struct {
	mu      sync.Mutex
	pending []string
}

// ContentFileArgs recognises shell file activations before CLI dispatch: a
// file with an importable extension, or a directory given by an absolute
// path (a relative one may be meant as a CLI word, such as a command whose
// name is also a folder in the working directory).
func ContentFileArgs(args []string) []string {
	var files []string
	for _, arg := range args {
		if strings.HasPrefix(arg, "-") || strings.TrimSpace(arg) == "" {
			continue
		}
		path, err := filepath.Abs(arg)
		if err != nil {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		switch {
		case info.Mode().IsRegular() && resimport.IsImportExtension(arg):
			files = append(files, path)
		case info.IsDir() && filepath.IsAbs(arg):
			files = append(files, filepath.Clean(path))
		}
	}
	return files
}

func QueueContentFiles(args []string) {
	files := ContentFileArgs(args)
	if len(files) == 0 {
		return
	}
	FileOpens.mu.Lock()
	FileOpens.pending = append(FileOpens.pending, files...)
	FileOpens.mu.Unlock()
	if a := application.Get(); a != nil {
		go launch.RestoreLauncherWindow()
		a.Event.Emit(fileOpenEvent)
	}
}

// TakeFiles hands out every file waiting to be imported.
func (s *FileOpenService) TakeFiles() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) == 0 {
		return nil
	}
	files := s.pending
	s.pending = nil
	return files
}
