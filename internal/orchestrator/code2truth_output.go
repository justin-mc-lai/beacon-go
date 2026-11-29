package orchestrator

import (
	"fmt"
	"os"
	"path/filepath"
)

// Open each component without accepting aliases, including aliases to canonical
// files inside the project. Rooted atomic renames never truncate linked targets.
func openCode2TruthOutput(project, slug string) (*os.Root, error) {
	root, err := os.OpenRoot(project)
	if err != nil {
		return nil, err
	}
	for _, part := range []string{".beacon", "code2truth", slug} {
		info, err := root.Lstat(part)
		if os.IsNotExist(err) {
			err = root.Mkdir(part, 0o755)
			if err == nil {
				info, err = root.Lstat(part)
			}
		} else if err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
			err = fmt.Errorf("code2truth_output_invalid: output directory must not be a file or alias: %s", part)
		}
		if err != nil {
			root.Close()
			return nil, err
		}
		next, err := root.OpenRoot(part)
		root.Close()
		if err != nil {
			return nil, err
		}
		opened, err := next.Stat(".")
		if err != nil || !os.SameFile(info, opened) {
			next.Close()
			return nil, fmt.Errorf("code2truth_output_invalid: output directory changed during open: %s", part)
		}
		root = next
	}
	for _, file := range []string{"intake.json", "intake.md"} {
		info, err := root.Lstat(file)
		if os.IsNotExist(err) {
			continue
		}
		if err == nil && !info.Mode().IsRegular() {
			err = fmt.Errorf("code2truth_output_invalid: output must be a regular file: %s", file)
		}
		if err != nil {
			root.Close()
			return nil, err
		}
	}
	return root, nil
}

func writeCode2TruthArtifact(root *os.Root, name string, raw []byte) error {
	temp := ".intake-" + uniqueStamp() + filepath.Ext(name)
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer root.Remove(temp)
	_, writeErr := file.Write(raw)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return root.Rename(temp, name)
}
