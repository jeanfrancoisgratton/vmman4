// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/volume/storage_specs.go

package volume

import (
	"encoding/xml"
	"fmt"

	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	"libvirt.org/go/libvirt"
)

// GetStorageSpecs4VM returns the disk inventory for the named domain, including
// device, storage type, image format, source, logical size, owning pool, and any
// backing chain reported by libvirt in the domain XML. Volume sizes and pool
// details are resolved through the storage pool API where possible.
//
// Backing-chain visibility depends on what libvirt reports in the domain XML.
// In particular, detected backing chains are most reliably exposed for active
// domains; an empty BackingChain on an inactive domain should not be interpreted
// as proof that the disk has no backing image.
func GetStorageSpecs4VM(vmName string, conn *libvirt.Connect) (VMStorageInfo, *ce.CustomError) {
	var cerr *ce.CustomError
	//var conn *libvirt.Connect

	if conn == nil {
		if cerr = connection.ResolveConnectionURI(); cerr != nil {
			return VMStorageInfo{}, cerr
		}
		if conn, cerr = shared.Connect2HVM(); cerr != nil {
			return VMStorageInfo{}, cerr
		}
		defer conn.Close()
	}

	dom, err := conn.LookupDomainByName(vmName)
	if err != nil {
		return VMStorageInfo{}, &ce.CustomError{Title: "GetStorageSpecs4VM: domain lookup failed", Message: err.Error()}
	}
	defer dom.Free()

	xmlDesc, err := dom.GetXMLDesc(0)
	if err != nil {
		return VMStorageInfo{}, &ce.CustomError{Title: "GetStorageSpecs4VM: cannot get domain XML", Message: err.Error()}
	}

	var dXML domainXML
	if err := xml.Unmarshal([]byte(xmlDesc), &dXML); err != nil {
		return VMStorageInfo{}, &ce.CustomError{Title: "GetStorageSpecs4VM: cannot parse domain XML", Message: err.Error()}
	}

	info := VMStorageInfo{DomainName: vmName}

	for _, d := range dXML.Devices.Disks {
		if d.Device == "cdrom" || d.Device == "floppy" {
			continue
		}

		di := DiskInfo{Device: d.Target.Dev, Type: d.Type, Format: d.Driver.Type}

		switch d.Type {
		case "file":
			di.SourcePath = d.Source.File
		case "block":
			di.SourcePath = d.Source.Dev
		case "network":
			di.SourcePath = d.Source.Name
		default:
			if d.Source.Pool != "" && d.Source.Volume != "" {
				di.SourcePath = fmt.Sprintf("pool:%s/volume:%s", d.Source.Pool, d.Source.Volume)
			}
		}

		di.SizeBytes, di.PoolName, di.PoolTargetPath, di.PoolState = resolveVolumeInfo(conn, di.SourcePath, d.Source.Pool, d.Source.Volume)
		di.BackingChain = resolveBackingChain(conn, d.BackingStore)
		info.Disks = append(info.Disks, di)
	}

	info.DiskCount = len(info.Disks)

	return info, nil
}

// resolveBackingChain converts the nested backingStore elements reported by
// libvirt into a flat, ordered inventory. The first entry is the immediate
// backing image; the last entry is the base image. A terminal empty
// <backingStore/> element marks the end of the chain and is not returned.
func resolveBackingChain(conn *libvirt.Connect, backing *backingStoreXML) []BackingStoreInfo {
	var chain []BackingStoreInfo
	for current := backing; current != nil; current = current.BackingStore {
		path := current.Source.File
		if path == "" {
			path = current.Source.Dev
		}
		if path == "" {
			path = current.Source.Name
		}
		if path == "" && current.Source.Pool != "" && current.Source.Volume != "" {
			path = fmt.Sprintf("pool:%s/volume:%s", current.Source.Pool, current.Source.Volume)
		}
		// An empty element is libvirt's explicit end-of-chain marker.
		if path == "" {
			break
		}

		entry := BackingStoreInfo{Type: current.Type, Format: current.Format.Type, SourcePath: path, PoolName: "n/a", PoolTargetPath: "n/a", PoolState: "n/a"}
		entry.SizeBytes, entry.PoolName, entry.PoolTargetPath, entry.PoolState = resolveVolumeInfo(conn, path, current.Source.Pool, current.Source.Volume)
		chain = append(chain, entry)
	}
	return chain
}
