// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/storagepool/list.go

package storagepool

import (
	"fmt"
	"os"

	"vmman4/connection"
	"vmman4/shared"
	"vmman4/volume"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hf "github.com/jeanfrancoisgratton/helperFunctions/v5"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"libvirt.org/go/libvirt"
)

// ListStoragePools enumerates all storage pools (active and inactive) and
// returns their paths / disk names along with the volumes each contains.
func ListStoragePools() ([]StoragePoolInfo, *ce.CustomError) {
	var cerr *ce.CustomError
	var conn *libvirt.Connect

	if cerr = connection.ResolveConnectionURI(); cerr != nil {
		return nil, cerr
	}
	if conn, cerr = shared.Connect2HVM(); cerr != nil {
		return nil, cerr
	}
	defer conn.Close()

	activePools, err := conn.ListAllStoragePools(libvirt.CONNECT_LIST_STORAGE_POOLS_ACTIVE)
	if err != nil {
		return nil, &ce.CustomError{Title: "ListStoragePools: cannot list active pools", Message: err.Error()}
	}

	inactivePools, err := conn.ListAllStoragePools(libvirt.CONNECT_LIST_STORAGE_POOLS_INACTIVE)
	if err != nil {
		return nil, &ce.CustomError{Title: "ListStoragePools: cannot list inactive pools", Message: err.Error()}
	}

	allPools := append(activePools, inactivePools...)
	result := make([]StoragePoolInfo, 0, len(allPools))

	for _, p := range allPools {
		defer p.Free()

		name, err := p.GetName()
		if err != nil {
			continue
		}

		uuid, _ := p.GetUUIDString()
		pinfo := StoragePoolInfo{Name: name, UUID: uuid, Type: shared.PoolType(&p)}

		if poolInfo, err := p.GetInfo(); err == nil {
			pinfo.State = shared.PoolStateString(poolInfo.State)
			// For directory pools, libvirt reports filesystem availability for
			// the filesystem containing the pool target. This is the useful
			// capacity figure for migration pre-flight checks.
			if pinfo.Type == "dir" && poolInfo.State == libvirt.STORAGE_POOL_RUNNING {
				pinfo.AvailableBytes = poolInfo.Available
				pinfo.AvailableSpaceKnown = true
			}
		}

		pinfo.TargetPath = shared.PoolTargetPath(&p)

		if pinfo.State == "running" {
			if vols, err := p.ListAllStorageVolumes(0); err == nil {
				for _, v := range vols {
					defer v.Free()
					vname, _ := v.GetName()
					vpath, _ := v.GetPath()
					var vcap uint64
					if vi, err := v.GetInfo(); err == nil {
						vcap = vi.Capacity
					}
					pinfo.Volumes = append(pinfo.Volumes, volume.VolumeInfo{Name: vname, Path: vpath, SizeBytes: vcap})
				}
			}
		}

		result = append(result, pinfo)
	}

	if !shared.QuietOutput {
		if err := displayPoolList(result); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// displayPoolList : actual table rendering of the storage pool list
func displayPoolList(result []StoragePoolInfo) *ce.CustomError {
	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"Pool name", "UUID", "# volumes", "Pool path", "Pool state", "Pool size (GB)", "Free space (GB)"})

	for _, p := range result {
		var vSizes string
		var volumeSize uint64
		for _, v := range p.Volumes {
			volumeSize += v.SizeBytes
		}
		if convertedSize, e := hf.BytesToUnit(volumeSize, 'g', 3); e != nil {
			return &ce.CustomError{Title: "Unable to convert disk size units", Message: e.Error()}
		} else {
			vSizes = hf.SI(convertedSize) + " GB"
		}

		freeSpace := "n/a"
		if p.AvailableSpaceKnown {
			if convertedSize, e := hf.BytesToUnit(p.AvailableBytes, 'g', 3); e != nil {
				return &ce.CustomError{Title: "Unable to convert available storage units", Message: e.Error()}
			} else {
				freeSpace = hf.SI(convertedSize) + " GB"
			}
		}

		t.AppendRow([]any{p.Name, p.UUID, len(p.Volumes), p.TargetPath, p.State, vSizes, freeSpace})
	}
	t.SortBy([]table.SortBy{
		{Name: "Pool name", Mode: table.Asc},
	})

	t.SetStyle(table.StyleColoredBlackOnYellowWhite)
	t.Style().Color.Header = text.Colors{text.FgHiWhite, text.Bg256Color(94)}
	t.Style().Format.Header = text.FormatDefault

	t.SetRowPainter(table.RowPainterWithAttributes(
		func(row table.Row, attr table.RowAttributes) text.Colors {
			fg := text.Fg256Color(0)
			// Alternating backgrounds
			bg := text.Bg256Color(252)
			if attr.NumberSorted%2 == 0 {
				bg = text.Bg256Color(254)
			}

			if row[4] == "running" {
				fg = text.Fg256Color(28)
			}
			return text.Colors{fg, bg}
		},
	))
	t.Render()
	fmt.Println()

	return nil
}
