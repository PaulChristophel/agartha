package playbooks

import (
	"fmt"
	"unicode"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/gitsource"
)

// File is a file of a project in an export.
type File struct {
	Path string `json:"path" example:"roles/web/tasks/main.yml"`
	// Content is the text of the file.
	Content string `json:"content,omitempty"`
	// Base64 holds a file that isn't text.
	Base64     []byte `json:"base64,omitempty" swaggertype:"string" format:"base64"`
	Executable bool   `json:"executable,omitempty"`
}

// Unpack returns the files of a stored project, ordered by path.
func Unpack(archive []byte) ([]File, error) {
	stored, err := readProject(archive, false, "")
	if err != nil {
		return nil, err
	}
	files := make([]File, 0, len(stored.files))
	for _, name := range stored.names() {
		file := File{Path: name, Executable: stored.files[name].executable}
		if data := stored.files[name].data; isText(data) {
			file.Content = string(data)
		} else {
			file.Base64 = data
		}
		files = append(files, file)
	}
	return files, nil
}

// isText tells whether YAML can hold the contents as they are.
func isText(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	for _, r := range string(data) {
		if (unicode.IsControl(r) && r != '\n' && r != '\t' && r != '\r') || r == '\uFEFF' || r == '\uFFFE' || r == '\uFFFF' {
			return false
		}
	}
	return true
}

// Pack makes the archive of a project from its files.
func Pack(files []File) ([]byte, error) {
	packed := &project{files: map[string]projectFile{}}
	total := 0
	for _, file := range files {
		data := file.Base64
		if len(data) == 0 {
			data = []byte(file.Content)
		} else if file.Content != "" {
			return nil, fmt.Errorf("%s has both content and base64", file.Path)
		}
		if !gitsource.SafePath(file.Path) || ignored(file.Path) {
			return nil, fmt.Errorf("%q can't be used as a file name", file.Path)
		}
		if _, found := packed.files[file.Path]; found {
			return nil, fmt.Errorf("the project has %s twice", file.Path)
		}
		if total += len(data); total > maxProjectSize {
			return nil, fmt.Errorf("the project is larger than %d MB", maxProjectSize>>20)
		}
		packed.files[file.Path] = projectFile{data: data, executable: file.Executable}
	}
	return packed.pack()
}

// Change applies changes to the files in an archive, which can be empty. Null deletes a file. Unlike
// the archives of playbooks, the new one doesn't have to fit through Salt.
func Change(archive []byte, changes map[string]*string) ([]byte, error) {
	files := &project{files: map[string]projectFile{}}
	if len(archive) > 0 {
		var err error
		if files, err = readProject(archive, false, ""); err != nil {
			return nil, err
		}
	}
	if err := files.apply(changes); err != nil {
		return nil, err
	}
	return files.zip()
}
