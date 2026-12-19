// Build in a private, detached host clone. Tinyserve pins the resulting
// executable and runs it without args. The receiver never runs checkout code
// downloaded from the triggering revision.
package main

import (
	"bytes"
	"embed"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"syscall"
)

//go:embed recurring_host.py tinyserve_deploy.py forward_host.py forward_cutover.py keinemagie_lifecycle.py
var installed embed.FS

// Tinyserve executes a private copy. Bind resources to the reviewed installation,
// never the queue, caller environment, working directory or argv[0].
var installDir string

func launch() {
	if len(os.Args) != 1 {
		return
	}
	dir := installDir
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return
	}
	names, err := installed.ReadDir(".")
	if err != nil {
		return
	}
	for _, entry := range names {
		path := filepath.Join(dir, entry.Name())
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0022 != 0 {
			return
		}
		want, err := installed.ReadFile(entry.Name())
		if err != nil {
			return
		}
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			return
		}
	}
	owner, err := user.Current()
	if err != nil || !filepath.IsAbs(owner.HomeDir) || os.Chdir(dir) != nil {
		return
	}
	env := []string{"HOME=" + owner.HomeDir, "PATH=/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=en_US.UTF-8", "GIT_TERMINAL_PROMPT=0", "GH_PROMPT_DISABLED=1", "GIT_NO_REPLACE_OBJECTS=1"}
	const python = "/usr/bin/python3"
	syscall.Exec(python, []string{python, "-I", "-B", "-S", filepath.Join(dir, "recurring_host.py")}, env)
}

func main() {
	launch()
	fmt.Println(`{"state":"blocked"}`)
}
