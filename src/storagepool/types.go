// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/storagepool/types.go

package storagepool

import "vmman4/volume"

// KeepPoolStorage mirrors vm.KeepStorage: when true, RemovePool only
// undefines the pool(s) and leaves the underlying storage (directory/disk)
// untouched.
var KeepPoolStorage bool

// StoragePoolInfo describes a single libvirt storage pool.
type StoragePoolInfo struct {
	Name                string
	UUID                string
	Type                string // libvirt storage backend type (dir, fs, logical, …)
	State               string // "running", "inactive", …
	TargetPath          string // mount point / directory (empty for network pools)
	AvailableBytes      uint64 // filesystem space available to a directory-backed pool
	AvailableSpaceKnown bool   // distinguishes unavailable data from a genuinely empty filesystem
	Volumes             []volume.VolumeInfo
}
