//go:build linux

package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnknownMounts(t *testing.T) {
	const info = `3072 2619 0:95 / / ro,relatime - overlay overlay rw
3074 3072 0:536 / /proc rw,nosuid - proc proc rw
2804 3074 0:536 /sys /proc/sys ro,nosuid - proc proc rw
3086 3075 0:422 / /dev/shm rw,nosuid - tmpfs shm rw,size=65536k
3081 3072 8:48 /pods/x/etc-hosts /etc/hosts rw,relatime - ext4 /dev/sdd rw
3080 3072 0:103 /dir /work rw,relatime,idmapped - tmpfs tmpfs rw,size=20480k
3090 3072 8:48 /volumes/1 /var/lib/postgresql rw,relatime - ext4 /dev/sdd rw
`
	require.Equal(t, []string{"/var/lib/postgresql"}, unknownMounts(info, []string{"/work"}))
	require.Empty(t, unknownMounts(info, []string{"/work", "/var/lib/postgresql"}))
	const twice = info + "3091 3072 8:48 /volumes/2 /work rw,relatime - ext4 /dev/sdd rw\n"
	require.Equal(t, []string{"/work"}, unknownMounts(twice, []string{"/work", "/var/lib/postgresql"}))
}
