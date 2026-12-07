// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/volume/types.go

package volume

import "encoding/xml"

// DiskInfo describes a single disk attached to a VM.
type DiskInfo struct {
	Device         string             // e.g. "vda", "sda"
	Type           string             // e.g. "file", "block", "network"
	Format         string             // image format from the disk driver, e.g. qcow2 or raw
	SourcePath     string             // file path, pool volume, or network source
	SizeBytes      uint64             // logical capacity in bytes (0 if unavailable)
	PoolName       string             // owning storage pool name, or "n/a" if none
	PoolTargetPath string             // owning storage pool's target path, or "n/a" if none
	PoolState      string             // owning storage pool's state, or "n/a" if none
	BackingChain   []BackingStoreInfo // immediate parent through base image
}

// BackingStoreInfo describes one image in a disk's backing chain.
type BackingStoreInfo struct {
	Type           string // backing storage type, e.g. file or block
	Format         string // image format, e.g. qcow2 or raw
	SourcePath     string
	SizeBytes      uint64 // logical capacity; zero when not resolvable as a libvirt volume
	PoolName       string
	PoolTargetPath string
	PoolState      string
}

// VMStorageInfo is the result of GetStorageSpecs4VM.
type VMStorageInfo struct {
	DomainName string
	DiskCount  int
	Disks      []DiskInfo
}

// VolumeInfo describes a volume inside a storage pool.
type VolumeInfo struct {
	Name      string
	Path      string
	SizeBytes uint64
}

// ─── Internal XML structs ─────────────────────────────────────────────────────

type domainXML struct {
	XMLName xml.Name   `xml:"domain"`
	Devices devicesXML `xml:"devices"`
}

type devicesXML struct {
	Disks []diskXML `xml:"disk"`
}

type diskXML struct {
	Type         string           `xml:"type,attr"`
	Device       string           `xml:"device,attr"`
	Driver       diskDriver       `xml:"driver"`
	Source       diskSource       `xml:"source"`
	Target       diskTarget       `xml:"target"`
	BackingStore *backingStoreXML `xml:"backingStore"`
}

type backingStoreXML struct {
	Type         string           `xml:"type,attr"`
	Format       diskFormat       `xml:"format"`
	Source       diskSource       `xml:"source"`
	BackingStore *backingStoreXML `xml:"backingStore"`
}

type diskFormat struct {
	Type string `xml:"type,attr"`
}

type diskDriver struct {
	Type string `xml:"type,attr"`
}

type diskSource struct {
	File   string `xml:"file,attr"`
	Dev    string `xml:"dev,attr"`
	Name   string `xml:"name,attr"`
	Pool   string `xml:"pool,attr"`
	Volume string `xml:"volume,attr"`
}

type diskTarget struct {
	Dev string `xml:"dev,attr"`
	Bus string `xml:"bus,attr"`
}

// volumeRow is a single line of the `vol list` table.
type volumeRow struct {
	pool string
	name string
	path string
	size uint64
}
