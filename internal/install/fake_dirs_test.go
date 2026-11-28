package install

import (
	"io/fs"
	"strings"
)

// Dir, Mkdir and RemoveDir are fakeFiles' directories, each with its mode.
func (f *fakeFiles) Dir(path string) (fs.FileMode, error) {
	mode, ok := f.dirs[path]
	if !ok {
		return 0, fs.ErrNotExist
	}
	return mode, nil
}

func (f *fakeFiles) Mkdir(path string, mode fs.FileMode) error {
	if err := f.failMkdir[path]; err != nil {
		return err
	}
	f.made = append(f.made, path)
	f.ops = append(f.ops, "mkdir "+path)
	f.dirs[path] = mode
	return nil
}

// RemoveDir removes the directory and the files under it.
func (f *fakeFiles) RemoveDir(path string) error {
	f.unmade = append(f.unmade, path)
	f.ops = append(f.ops, "rmdir "+path)
	delete(f.dirs, path)
	for name := range f.files {
		if strings.HasPrefix(name, path+"/") {
			delete(f.files, name)
		}
	}
	return nil
}

func (f *fakeFiles) Remove(path string) error {
	if err := f.failRemove[path]; err != nil {
		return err
	}
	if _, ok := f.files[path]; !ok {
		return fs.ErrNotExist
	}
	f.removes = append(f.removes, path)
	delete(f.files, path)
	return nil
}
