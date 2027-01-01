package playbooks

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/PaulChristophel/agartha/server/gitsource"
)

const (
	// Salt repeats a job's arguments in the return of every minion, so archives must stay small.
	maxArchiveSize = 300 << 10
	// Limits for what is read before unneeded files are left out.
	maxUploadSize   = 4 << 20
	maxProjectFiles = 1000
	maxProjectSize  = 10 << 20
)

// A path outside of this can't be passed to ansible.playbooks, which doesn't quote it.
var entryPattern = regexp.MustCompile(`^[\w][\w./-]*\.ya?ml$`)

type projectFile struct {
	data       []byte
	executable bool
}

// project is a playbook with the files that it needs, such as roles and templates.
type project struct {
	files    map[string]projectFile
	warnings []string
}

// readProject reads a zip file. Below strip it leaves out the folder that wraps all files, and it
// keeps only the files in the given folder.
func readProject(archive []byte, strip bool, folder string) (*project, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, errors.New("the file is not a valid zip archive")
	}
	prefix := ""
	if strip {
		prefix = commonFolder(reader.File)
	}
	if folder = strings.Trim(folder, "/"); folder != "" {
		prefix += folder + "/"
	}

	result := &project{files: map[string]projectFile{}}
	links, total := 0, 0
	for _, file := range reader.File {
		name, found := strings.CutPrefix(strings.ReplaceAll(file.Name, `\`, "/"), prefix)
		if !found || name == "" || strings.HasSuffix(name, "/") || ignored(name) {
			continue
		}
		if !gitsource.SafePath(name) {
			return nil, fmt.Errorf("the archive holds the unsafe path %q", name)
		}
		if !file.Mode().IsRegular() {
			links++
			continue
		}
		if len(result.files) == maxProjectFiles {
			return nil, fmt.Errorf("the project has more than %d files", maxProjectFiles)
		}
		data, err := readFile(file, maxProjectSize-total)
		if err != nil {
			return nil, err
		}
		total += len(data)
		result.files[name] = projectFile{data: data, executable: file.Mode()&0o111 != 0}
	}
	if len(result.files) == 0 {
		return nil, errors.New("the archive holds no files in that folder")
	}
	if links > 0 {
		result.warnings = append(result.warnings, fmt.Sprintf("Left out %d symbolic links, which projects can't hold.", links))
	}
	return result, nil
}

func readFile(file *zip.File, limit int) ([]byte, error) {
	content, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("%s can't be read from the archive", file.Name)
	}
	defer func() { _ = content.Close() }()
	data, err := io.ReadAll(io.LimitReader(content, int64(limit)+1))
	if err != nil {
		return nil, fmt.Errorf("%s can't be read from the archive", file.Name)
	}
	if len(data) > limit {
		return nil, fmt.Errorf("the project is larger than %d MB. Use a folder with fewer files", maxProjectSize>>20)
	}
	return data, nil
}

// apply changes, adds and deletes files. Changed files keep their permissions, and new scripts can
// be executed.
func (p *project) apply(changes map[string]*string) error {
	for name, content := range changes {
		if content == nil {
			delete(p.files, name)
			continue
		}
		if !gitsource.SafePath(name) || ignored(name) {
			return fmt.Errorf("%q can't be used as a file name", name)
		}
		file, found := p.files[name]
		if !found {
			file.executable = strings.HasPrefix(*content, "#!")
		}
		file.data = []byte(*content)
		p.files[name] = file
	}
	if len(changes) == 0 {
		return nil
	}

	if len(p.files) > maxProjectFiles {
		return fmt.Errorf("the project has more than %d files", maxProjectFiles)
	}
	total := 0
	for name, file := range p.files {
		total += len(file.data)
		for folder := path.Dir(name); folder != "."; folder = path.Dir(folder) {
			if _, found := p.files[folder]; found {
				return fmt.Errorf("%s can't be both a file and a folder", folder)
			}
		}
	}
	if total > maxProjectSize {
		return fmt.Errorf("the project is larger than %d MB", maxProjectSize>>20)
	}
	return nil
}

func ignored(name string) bool {
	top, _, _ := strings.Cut(name, "/")
	return slices.Contains([]string{".git", ".github", ".gitlab", "__MACOSX"}, top) || path.Base(name) == ".DS_Store"
}

// commonFolder returns the folder that holds every file, as repository archives have.
func commonFolder(files []*zip.File) string {
	common := ""
	for _, file := range files {
		folder, _, nested := strings.Cut(file.Name, "/")
		if folder == "__MACOSX" {
			continue
		}
		if !nested || (common != "" && common != folder+"/") {
			return ""
		}
		common = folder + "/"
	}
	return common
}

func (p *project) names() []string {
	names := make([]string, 0, len(p.files))
	for name := range p.files {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// pack is zip for archives that go through Salt.
func (p *project) pack() ([]byte, error) {
	packed, err := p.zip()
	if err == nil && len(packed) > maxArchiveSize {
		return nil, fmt.Errorf("the project is %d KB compressed, and at most %d KB fit through Salt. Use a folder with fewer files", (len(packed)+1023)>>10, maxArchiveSize>>10)
	}
	return packed, err
}

// zip writes the same bytes for the same files, so that unchanged projects can be recognized.
func (p *project) zip() ([]byte, error) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range p.names() {
		file := p.files[name]
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		mode := fs.FileMode(0o600)
		if file.executable {
			mode = 0o700
		}
		header.SetMode(mode)
		target, err := writer.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := target.Write(file.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

// entries lists the playbooks that can be run, the most likely one first.
func (p *project) entries() []string {
	found := []string{}
	for _, name := range p.names() {
		if !entryPattern.MatchString(name) {
			continue
		}
		if _, err := parse(string(p.files[name].data)); err == nil {
			found = append(found, name)
		}
	}
	rank := func(name string) int {
		rank := 10 * strings.Count(name, "/")
		if base := strings.TrimSuffix(path.Base(name), path.Ext(name)); base != "site" && base != "main" {
			rank++
		}
		return rank
	}
	slices.SortStableFunc(found, func(a, b string) int { return rank(a) - rank(b) })
	return found
}

// content returns the playbook that a project starts with.
func (p *project) content(entry string) (string, error) {
	file, found := p.files[entry]
	if !found || !entryPattern.MatchString(entry) {
		return "", errors.New("choose a playbook from the project")
	}
	if _, err := parse(string(file.data)); err != nil {
		return "", fmt.Errorf("%s: %w", entry, err)
	}
	return string(file.data), nil
}
