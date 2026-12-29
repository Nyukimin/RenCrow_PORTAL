// Explicit one-machine staging into the ignored embedded asset directory. No network I/O.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"github.com/Nyukimin/RenCrow_PORTAL/internal/housepersonpack"
	"os"
	"path/filepath"
)

func stage(source, dest string) error {
	// Read an approved exact source folder; symlinks inside it are rejected by pack.Read.
	files, err := housepersonpack.Read(os.DirFS(source), ".")
	if err != nil {
		return err
	}
	if _, err = os.Lstat(dest); err == nil {
		d, err := os.Lstat(dest)
		if err != nil || !d.IsDir() {
			return fmt.Errorf("destination is not a regular directory")
		}
		old, err := housepersonpack.Read(os.DirFS(dest), ".")
		if err != nil {
			return fmt.Errorf("destination is occupied; left unchanged: %w", err)
		}
		for name, data := range files {
			if !bytes.Equal(data, old[name]) {
				return fmt.Errorf("destination contains different assets; left unchanged")
			}
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	parent := filepath.Dir(dest)
	tmp, err := os.MkdirTemp(parent, ".house-person-staging-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // only the unique, private scratch folder created by this call
	for name, data := range files {
		if err = os.WriteFile(filepath.Join(tmp, name), data, 0600); err != nil {
			return err
		}
	}
	if _, err = housepersonpack.Read(os.DirFS(tmp), "."); err != nil {
		return err
	}
	// Refuse a concurrently staged destination, and preserve every existing non-empty directory.
	if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("destination changed; left unchanged")
	}
	return os.Rename(tmp, dest)
}
func main() {
	source := flag.String("source", "", "directory of an authorized manifest + five local GLB models")
	flag.Parse()
	if *source == "" {
		fmt.Fprintln(os.Stderr, "-source is required; no model network fetch is performed")
		os.Exit(2)
	}
	if _, err := os.Stat("go.mod"); err != nil {
		fmt.Fprintln(os.Stderr, "run in the PORTAL repository root")
		os.Exit(2)
	}
	dest := filepath.Join("internal", "portal", filepath.FromSlash(housepersonpack.EmbeddedDir))
	if err := stage(*source, dest); err != nil {
		fmt.Fprintln(os.Stderr, "model staging:", err)
		os.Exit(1)
	}
	fmt.Println("Optional model pack verified in ignored local embedded asset directory. Rebuild only for authorized private deployment.")
}
