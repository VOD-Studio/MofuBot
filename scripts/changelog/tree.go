package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type noteFile struct {
	body       string
	executable bool
}

type noteTree struct {
	pending map[string]noteFile
	history map[string]map[string]noteFile
}

func newNoteTree() noteTree {
	return noteTree{pending: make(map[string]noteFile), history: make(map[string]map[string]noteFile)}
}

func (tree noteTree) equal(other noteTree) bool {
	return maps.Equal(tree.pending, other.pending) && maps.EqualFunc(tree.history, other.history, maps.Equal)
}

func directory(root *os.Root, path string) error {
	info, err := root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s 应为普通目录", path)
	}
	return nil
}

func workNotes(root *os.Root) (noteTree, error) {
	tree := newNoteTree()
	if err := directory(root, "changes"); err == nil {
		if err := workFiles(root, "changes", tree.pending); err != nil {
			return noteTree{}, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return noteTree{}, err
	}
	if err := directory(root, "changelog"); err != nil {
		return noteTree{}, err
	}
	versions, err := fs.ReadDir(root.FS(), "changelog")
	if err != nil {
		return noteTree{}, err
	}
	for _, dir := range versions {
		path := "changelog/" + dir.Name()
		if !dir.IsDir() {
			return noteTree{}, fmt.Errorf("%s 应为普通目录", path)
		}
		files := make(map[string]noteFile)
		if err := workFiles(root, path, files); err != nil {
			return noteTree{}, err
		}
		tree.history[dir.Name()] = files
	}
	return tree, nil
}

func workFiles(root *os.Root, dir string, files map[string]noteFile) error {
	entries, err := fs.ReadDir(root.FS(), dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := dir + "/" + entry.Name()
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s 应为普通文件，不允许嵌套或符号链接", path)
		}
		body, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		files[entry.Name()] = noteFile{body: string(body), executable: info.Mode().Perm()&0o100 != 0}
	}
	return nil
}

func resolveCommit(ref string) (string, error) {
	out, err := git("rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	return strings.TrimSpace(out), err
}

func git(args ...string) (string, error) {
	return gitWithInput("", args...)
}

func gitWithInput(input string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.Output()
	return string(out), err
}

func commitNotes(commit string) (noteTree, error) {
	listing, err := git("ls-tree", "-rtz", "--full-tree", commit, "--", "changelog", "changes")
	if err != nil {
		return noteTree{}, err
	}
	var input strings.Builder
	type blob struct {
		id, name   string
		files      map[string]noteFile
		executable bool
	}
	var blobs []blob
	tree := newNoteTree()
	for line := range strings.SplitSeq(strings.TrimSuffix(listing, "\x00"), "\x00") {
		if line == "" {
			continue
		}
		header, path, _ := strings.Cut(line, "\t")
		fields := strings.Fields(header)
		if len(fields) != 3 {
			return noteTree{}, fmt.Errorf("无法读取 Git 更新记录")
		}
		mode, id := fields[0], fields[2]
		parts := strings.Split(path, "/")
		var files map[string]noteFile
		switch {
		case len(parts) == 1 && mode == "040000":
			continue
		case parts[0] == "changelog" && len(parts) == 2 && mode == "040000":
			tree.history[parts[1]] = make(map[string]noteFile)
			continue
		case parts[0] == "changes" && len(parts) == 2:
			files = tree.pending
		case parts[0] == "changelog" && len(parts) == 3:
			files = tree.history[parts[1]]
		}
		if files == nil || (mode != "100644" && mode != "100755") {
			return noteTree{}, fmt.Errorf("%s 应为普通目录或普通纸条，不允许嵌套或符号链接", path)
		}
		blobs = append(blobs, blob{id: id, name: parts[len(parts)-1], files: files, executable: mode == "100755"})
		input.WriteString(id)
		input.WriteByte('\n')
	}
	if len(tree.history) == 0 {
		return noteTree{}, fmt.Errorf("基线中没有历史版本")
	}
	// cat-file 直接返回 Git 对象的原字节，不经过工作区的换行转换或过滤器。
	data, err := gitWithInput(input.String(), "cat-file", "--batch")
	if err != nil {
		return noteTree{}, err
	}
	for _, entry := range blobs {
		header, body, _ := strings.Cut(data, "\n")
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[0] != entry.id || fields[1] != "blob" {
			return noteTree{}, fmt.Errorf("无法读取 Git 纸条 %s", entry.name)
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 || size >= len(body) || body[size] != '\n' {
			return noteTree{}, fmt.Errorf("更新条目 %s 的长度无效", entry.name)
		}
		entry.files[entry.name] = noteFile{body: body[:size], executable: entry.executable}
		data = body[size+1:]
	}
	return tree, nil
}
