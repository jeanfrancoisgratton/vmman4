// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/storagepool/info.go

package storagepool

import (
	"encoding/xml"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"vmman4/connection"
	"vmman4/shared"
	"vmman4/volume"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hf "github.com/jeanfrancoisgratton/helperFunctions/v5"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"
)

// poolInfoXML : the subset of a storage pool's XML description shown by `pool info`.
type poolInfoXML struct {
	XMLName xml.Name `xml:"pool"`
	Type    string   `xml:"type,attr"`
	Source  struct {
		Hosts []struct {
			Name string `xml:"name,attr"`
			Port string `xml:"port,attr"`
		} `xml:"host"`
		Devices []struct {
			Path string `xml:"path,attr"`
		} `xml:"device"`
		Dir struct {
			Path string `xml:"path,attr"`
		} `xml:"dir"`
		Name   string `xml:"name"`
		Format struct {
			Type string `xml:"type,attr"`
		} `xml:"format"`
	} `xml:"source"`
	Target struct {
		Path        string `xml:"path"`
		Permissions struct {
			Mode  string `xml:"mode"`
			Owner string `xml:"owner"`
			Group string `xml:"group"`
		} `xml:"permissions"`
	} `xml:"target"`
}

// volInfoXML : the subset of a storage volume's XML description we need (image format).
type volInfoXML struct {
	Target struct {
		Format struct {
			Type string `xml:"type,attr"`
		} `xml:"format"`
	} `xml:"target"`
}

// poolVolumeDetail : per-volume details shown by `pool info`.
type poolVolumeDetail struct {
	name       string
	path       string
	format     string
	capacity   uint64
	allocation uint64
	usedBy     []string
}

// PoolInfo : Displays detailed, single-pool information as tab-separated key/value pairs.
func PoolInfo(poolName string) *ce.CustomError {
	if err := connection.ResolveConnectionURI(); err != nil {
		return err
	}
	conn, err := shared.Connect2HVM()
	if err != nil {
		return err
	}
	defer conn.Close()

	pool, perr := conn.LookupStoragePoolByName(poolName)
	if perr != nil {
		return &ce.CustomError{Title: "PoolInfo: pool " + poolName + " not found", Message: perr.Error()}
	}
	defer pool.Free()

	uuid, _ := pool.GetUUIDString()
	autostart, _ := pool.GetAutostart()
	persistent, _ := pool.IsPersistent()

	pinfo, gerr := pool.GetInfo()
	if gerr != nil {
		return &ce.CustomError{Title: "PoolInfo: unable to get pool info", Message: gerr.Error()}
	}
	state := shared.PoolStateString(pinfo.State)
	running := pinfo.State == libvirt.STORAGE_POOL_RUNNING

	xmlDesc, xerr := pool.GetXMLDesc(0)
	if xerr != nil {
		return &ce.CustomError{Title: "PoolInfo: unable to get pool XML", Message: xerr.Error()}
	}
	var px poolInfoXML
	if uerr := xml.Unmarshal([]byte(xmlDesc), &px); uerr != nil {
		return &ce.CustomError{Title: "PoolInfo: unable to parse pool XML", Message: uerr.Error()}
	}

	// Volumes can only be enumerated on an active pool
	var vols []poolVolumeDetail
	if running {
		vols = getPoolVolumes(conn, pool, poolName)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintf(w, "Hypervisor:\t%s\n", hftx.Blue(shared.ConnectURI))
	fmt.Fprintf(w, "Pool name:\t%s\n", hftx.Blue(poolName))
	fmt.Fprintf(w, "UUID:\t%s\n", hftx.Blue(uuid))
	fmt.Fprintf(w, "Type:\t%s\n", hftx.Blue(valueOrNA(px.Type)))
	fmt.Fprintf(w, "State:\t%s\n", hftx.Blue(state))
	fmt.Fprintf(w, "Persistent:\t%s\n", hftx.Blue(fmt.Sprintf("%t", persistent)))
	fmt.Fprintf(w, "Autostart:\t%s\n", hftx.Blue(fmt.Sprintf("%t", autostart)))
	fmt.Fprintf(w, "Target path:\t%s\n", hftx.Blue(valueOrNA(px.Target.Path)))
	fmt.Fprintf(w, "Permissions (mode/owner/group):\t%s\n", hftx.Blue(fmt.Sprintf("%s / %s / %s",
		valueOrNA(px.Target.Permissions.Mode), valueOrNA(px.Target.Permissions.Owner), valueOrNA(px.Target.Permissions.Group))))

	// Source details only make sense for non-dir pools (fs, netfs, logical, iscsi, ...)
	for _, h := range px.Source.Hosts {
		host := h.Name
		if h.Port != "" {
			host += ":" + h.Port
		}
		fmt.Fprintf(w, "Source host:\t%s\n", hftx.Blue(host))
	}
	for _, d := range px.Source.Devices {
		fmt.Fprintf(w, "Source device:\t%s\n", hftx.Blue(d.Path))
	}
	if px.Source.Dir.Path != "" {
		fmt.Fprintf(w, "Source directory:\t%s\n", hftx.Blue(px.Source.Dir.Path))
	}
	if px.Source.Name != "" {
		fmt.Fprintf(w, "Source name:\t%s\n", hftx.Blue(px.Source.Name))
	}
	if px.Source.Format.Type != "" {
		fmt.Fprintf(w, "Source format:\t%s\n", hftx.Blue(px.Source.Format.Type))
	}

	if running {
		capacity, cerr := toGB(pinfo.Capacity)
		if cerr != nil {
			return cerr
		}
		allocation, cerr := toGB(pinfo.Allocation)
		if cerr != nil {
			return cerr
		}
		available, cerr := toGB(pinfo.Available)
		if cerr != nil {
			return cerr
		}
		usedPct := "n/a"
		if pinfo.Capacity > 0 {
			usedPct = fmt.Sprintf("%.1f%%", float64(pinfo.Allocation)*100/float64(pinfo.Capacity))
		}
		fmt.Fprintf(w, "Capacity:\t%s\n", hftx.Blue(capacity))
		fmt.Fprintf(w, "Allocation:\t%s\n", hftx.Blue(allocation+" ("+usedPct+")"))
		fmt.Fprintf(w, "Available:\t%s\n", hftx.Blue(available))
	} else {
		fmt.Fprintf(w, "Capacity:\t%s\n", hftx.Blue("n/a (pool not running)"))
		fmt.Fprintf(w, "Allocation:\t%s\n", hftx.Blue("n/a (pool not running)"))
		fmt.Fprintf(w, "Available:\t%s\n", hftx.Blue("n/a (pool not running)"))
	}

	if !running {
		fmt.Fprintf(w, "# volumes:\t%s\n", hftx.Blue("n/a (pool not running)"))
		w.Flush()
		fmt.Println()
		return nil
	}

	fmt.Fprintf(w, "# volumes:\t%s\n", hftx.Blue(fmt.Sprintf("%d", len(vols))))
	var totalCap, totalAlloc uint64
	for _, v := range vols {
		totalCap += v.capacity
		totalAlloc += v.allocation
		vcap, cerr := toGB(v.capacity)
		if cerr != nil {
			return cerr
		}
		valloc, cerr := toGB(v.allocation)
		if cerr != nil {
			return cerr
		}
		usedBy := "unused"
		if len(v.usedBy) > 0 {
			usedBy = strings.Join(v.usedBy, ", ")
		}
		fmt.Fprintf(w, "  %s (format = %s):\t%s\n", hftx.Blue(v.name), hftx.Blue(valueOrNA(v.format)),
			hftx.Blue(fmt.Sprintf("%s capacity, %s allocated, used by: %s", vcap, valloc, usedBy)))
	}
	tcap, cerr := toGB(totalCap)
	if cerr != nil {
		return cerr
	}
	talloc, cerr := toGB(totalAlloc)
	if cerr != nil {
		return cerr
	}
	fmt.Fprintf(w, "  TOTAL:\t%s\n", hftx.Blue(fmt.Sprintf("%s capacity, %s allocated", tcap, talloc)))
	w.Flush()
	fmt.Println()

	return nil
}

// getPoolVolumes enumerates the pool's volumes, and cross-references every
// defined VM's disks to find out which VMs use each volume.
func getPoolVolumes(conn *libvirt.Connect, pool *libvirt.StoragePool, poolName string) []poolVolumeDetail {
	var result []poolVolumeDetail

	lvols, err := pool.ListAllStorageVolumes(0)
	if err != nil {
		return result
	}

	usage := volumeUsage(conn, poolName)

	for _, v := range lvols {
		var d poolVolumeDetail
		d.name, _ = v.GetName()
		d.path, _ = v.GetPath()
		if vi, err := v.GetInfo(); err == nil {
			d.capacity = vi.Capacity
			d.allocation = vi.Allocation
		}
		if vx, err := v.GetXMLDesc(0); err == nil {
			var vxml volInfoXML
			if xml.Unmarshal([]byte(vx), &vxml) == nil {
				d.format = vxml.Target.Format.Type
			}
		}
		d.usedBy = usage[d.path]
		if d.usedBy == nil {
			d.usedBy = usage["pool:"+poolName+"/volume:"+d.name]
		}
		v.Free()
		result = append(result, d)
	}

	sort.Slice(result, func(i, j int) bool { return result[i].name < result[j].name })
	return result
}

// volumeUsage maps a volume source path to the names of the VMs that have it as a disk.
// Only disks resolving to poolName are taken into account.
func volumeUsage(conn *libvirt.Connect, poolName string) map[string][]string {
	usage := map[string][]string{}

	doms, err := conn.ListAllDomains(0)
	if err != nil {
		return usage
	}
	for _, dom := range doms {
		name, nerr := dom.GetName()
		dom.Free()
		if nerr != nil {
			continue
		}
		specs, cerr := volume.GetStorageSpecs4VM(name, conn)
		if cerr != nil {
			continue
		}
		for _, d := range specs.Disks {
			if d.PoolName == poolName && d.SourcePath != "" {
				usage[d.SourcePath] = append(usage[d.SourcePath], name)
			}
		}
	}
	return usage
}

// toGB : converts a byte count to a "x.xx GB" string.
func toGB(bytes uint64) (string, *ce.CustomError) {
	s, err := hf.BytesToUnit(bytes, 'g', 2)
	if err != nil {
		return "", &ce.CustomError{Title: "PoolInfo: unable to convert size units", Message: err.Error()}
	}
	return s + " GB", nil
}

// valueOrNA : returns "n/a" for empty strings, otherwise the string itself.
func valueOrNA(s string) string {
	if s == "" {
		return "n/a"
	}
	return s
}
