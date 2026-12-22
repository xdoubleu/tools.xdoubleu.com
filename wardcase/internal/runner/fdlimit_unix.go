//go:build unix

package runner

import "golang.org/x/sys/unix"

// FileLimit is the process's open-file limit, soft and hard.
func FileLimit() (uint64, uint64, error) {
	return fileLimit(unix.Getrlimit)
}

// RaiseFileLimit lifts the soft open-file limit toward want, as far as the hard
// limit and the OS allow, and returns the limits after. Job VMs and the tools
// they spawn inherit it. Lowering is never done.
func RaiseFileLimit(want uint64) (uint64, uint64, error) {
	return raiseFileLimit(want, unix.Getrlimit, unix.Setrlimit)
}

func fileLimit(get func(int, *unix.Rlimit) error) (uint64, uint64, error) {
	var l unix.Rlimit
	if err := get(unix.RLIMIT_NOFILE, &l); err != nil {
		return 0, 0, err
	}
	return l.Cur, l.Max, nil
}

func raiseFileLimit(
	want uint64,
	get func(int, *unix.Rlimit) error,
	set func(int, *unix.Rlimit) error,
) (uint64, uint64, error) {
	soft, hard, err := fileLimit(get)
	if err != nil || soft >= want {
		return soft, hard, err
	}
	target := min(want, hard)
	// macOS refuses a soft limit above kern.maxfilesperproc even when the hard
	// limit is unlimited; fall back to what it does allow.
	for _, try := range []uint64{target, 10240} {
		if try <= soft || try > hard {
			continue
		}
		l := unix.Rlimit{Cur: try, Max: hard}
		if err = set(unix.RLIMIT_NOFILE, &l); err == nil {
			return fileLimit(get)
		}
	}
	return soft, hard, err
}
