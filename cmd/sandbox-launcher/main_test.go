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
	require.Equal(t, []string{"/var/lib/postgresql"}, unknownMounts(info, []string{"/work"}, false))
	require.Empty(t, unknownMounts(info, []string{"/work", "/var/lib/postgresql"}, false))
	const twice = info + "3091 3072 8:48 /volumes/2 /work rw,relatime - ext4 /dev/sdd rw\n"
	require.Equal(t, []string{"/work"}, unknownMounts(twice, []string{"/work", "/var/lib/postgresql"}, false))
}

// TestGVisorMounts has what a pod under gVisor showed, with an image that
// declares /var/lib/postgresql.
func TestGVisorMounts(t *testing.T) {
	const info = `34 33 0:38 / / ro - 9p none ro,trans=fd,rfdno=44,wfdno=44,aname=/,directfs
36 34 0:39 / /dev rw,nosuid - dev none rw,mode=0755
39 34 0:43 / /work rw - 9p none rw,trans=fd,rfdno=45,wfdno=45,aname=/,directfs
41 36 0:24 / /dev/shm rw - tmpfs none rw,size=65536k
42 34 0:47 / /etc/hosts rw - 9p none rw,trans=fd,rfdno=46,wfdno=46,aname=/,directfs
53 34 0:55 / /var/lib/postgresql rw - 9p none rw,trans=fd,rfdno=50,wfdno=50,aname=/,directfs
56 34 0:61 / /tmp rw - tmpfs none rw,mode=01777
`
	require.Equal(t, []string{"/var/lib/postgresql"}, unknownMounts(info, []string{"/work"}, true))
	require.Equal(t, []string{"/var/lib/postgresql", "/tmp"}, unknownMounts(info, []string{"/work"}, false), "without gVisor, a tmpfs at /tmp is a volume")
	// An image that declares /tmp gets a volume from outside, which is 9p.
	const volume = info + "57 34 0:62 / /tmp rw - 9p none rw,trans=fd,rfdno=52,wfdno=52,aname=/,directfs\n"
	require.Equal(t, []string{"/var/lib/postgresql", "/tmp"}, unknownMounts(volume, []string{"/work"}, true))
}
