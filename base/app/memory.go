package app

import (
	"io/fs"
	"os"
	"path"
	"runtime/debug"
	"strconv"
	"strings"
)

// unheld is what Go is given where nothing says what the app is held to.
const unheld = 384 << 20

// keepWithin has Go clear up sooner as the app nears the memory it is held to, and not grow past it. The quarter that is left is
// the database's and the program's own. GOMEMLIMIT says otherwise where somebody set it.
func keepWithin() {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	most := int64(unheld)
	if held := heldTo(os.DirFS("/")); held > 0 {
		most = held / 4 * 3
	}
	debug.SetMemoryLimit(most)
}

// heldTo is the least that the kernel holds the app to: a limit of its own or of a group it is in, or all the machine has. 0 is
// that nothing says.
func heldTo(root fs.FS) (least int64) {
	says := func(text string, each int64) {
		if n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil && (least == 0 || n*each < least) {
			least = n * each
		}
	}
	info, _ := fs.ReadFile(root, "proc/meminfo")
	if _, total, found := strings.Cut(string(info), "MemTotal:"); found {
		kb, _, _ := strings.Cut(total, "kB")
		says(kb, 1<<10)
	}
	groups, _ := fs.ReadFile(root, "proc/self/cgroup")
	for _, line := range strings.Split(string(groups), "\n") {
		parts := strings.SplitN(line, ":", 3)
		if len(parts) < 3 || parts[1] != "" && parts[1] != "memory" {
			continue
		}
		at, file := "sys/fs/cgroup", "memory.max"
		if parts[1] == "memory" {
			at, file = "sys/fs/cgroup/memory", "memory.limit_in_bytes"
		}
		// In a container the group's own folder is the root there, whatever it is called outside.
		for of := path.Join("/", parts[2]); ; of = path.Dir(of) {
			limit, _ := fs.ReadFile(root, path.Join(at, of, file))
			if says(string(limit), 1); of == "/" {
				break
			}
		}
	}
	return least
}
