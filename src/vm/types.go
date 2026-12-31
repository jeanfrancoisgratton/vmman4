// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/vm/types.go
// Original timestamp: 2026/05/27 18:46:59

package vm

import "libvirt.org/go/libvirt"

var ForceConsoleConnection = false
var KeepStorage = false
var SampleMode = false
var KillVM = false
var KeepSourceVM = false
var MigrateDestPool = ""

type vmInfo struct {
	viId              uint
	viName            string
	viState           string
	viMem             uint64
	viCpu             uint
	viSnapshots       uint
	viCurrentSnapshot string
	viInterfaceName   string
	viIPaddress       string
	viDiskCount       uint
	viDiskTotalSize   uint64 // bytes
	//viHypervisor       string
	//viOperatingSystem  string
	//viLastStatusChange string
	//viStoragePool string
	//viDisks       []volume.DiskInfo
}

// Data types used in vm migration:
type migrationDomainXML struct {
	Name string `xml:"name"`
	OS   struct {
		NVRAM *struct{} `xml:"nvram"`
	} `xml:"os"`
	Devices struct {
		HostDevices []struct{} `xml:"hostdev"`
		TPMDevices  []struct{} `xml:"tpm"`
		Interfaces  []struct {
			Source struct {
				Network string `xml:"network,attr"`
			} `xml:"source"`
		} `xml:"interface"`
		Disks []struct {
			Device string `xml:"device,attr"`
			Type   string `xml:"type,attr"`
			Driver struct {
				Type string `xml:"type,attr"`
			} `xml:"driver"`
			Source struct {
				File string `xml:"file,attr"`
			} `xml:"source"`
			BackingStore *struct {
				Source struct {
					File string `xml:"file,attr"`
					Dev  string `xml:"dev,attr"`
				} `xml:"source"`
				BackingStore *struct {
					Source struct {
						File string `xml:"file,attr"`
						Dev  string `xml:"dev,attr"`
					} `xml:"source"`
				} `xml:"backingStore"`
			} `xml:"backingStore"`
		} `xml:"disk"`
	} `xml:"devices"`
}

type migrationDisk struct {
	sourcePath string
	poolName   string
	volumeName string
	format     string
	capacity   uint64
	sourceVol  *libvirt.StorageVol
	destVol    *libvirt.StorageVol
}
