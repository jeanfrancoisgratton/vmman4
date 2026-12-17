// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/volume/list.go

package volume

import (
	"fmt"
	"os"

	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hf "github.com/jeanfrancoisgratton/helperFunctions/v5"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"libvirt.org/go/libvirt"
)

// ListVolumes prints all volumes in the named storage pool, or across every
// active pool on the hypervisor when poolName is empty.
func ListVolumes(poolName string) *ce.CustomError {
	if err := connection.ResolveConnectionURI(); err != nil {
		return err
	}
	conn, err := shared.Connect2HVM()
	if err != nil {
		return err
	}
	defer conn.Close()

	var pools []libvirt.StoragePool
	if poolName != "" {
		pool, perr := conn.LookupStoragePoolByName(poolName)
		if perr != nil {
			return &ce.CustomError{Title: fmt.Sprintf("ListVolumes: pool %q not found", poolName), Message: perr.Error()}
		}
		pools = append(pools, *pool)
	} else {
		active, lerr := conn.ListAllStoragePools(libvirt.CONNECT_LIST_STORAGE_POOLS_ACTIVE)
		if lerr != nil {
			return &ce.CustomError{Title: "ListVolumes: cannot list active pools", Message: lerr.Error()}
		}
		pools = active
	}

	var rows []volumeRow
	for _, p := range pools {
		defer p.Free()
		pname, _ := p.GetName()

		vols, verr := p.ListAllStorageVolumes(0)
		if verr != nil {
			continue
		}
		for _, v := range vols {
			vname, _ := v.GetName()
			vpath, _ := v.GetPath()
			var vsize uint64
			if vi, ierr := v.GetInfo(); ierr == nil {
				vsize = vi.Capacity
			}
			rows = append(rows, volumeRow{pool: pname, name: vname, path: vpath, size: vsize})
			v.Free()
		}
	}

	if shared.QuietOutput {
		return nil
	}

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"Volume name", "Pool", "Size (GB)", "Path"})

	for _, r := range rows {
		sizeGB, cerr := hf.BytesToUnit(r.size, 'g', 3)
		if cerr != nil {
			return &ce.CustomError{Title: "Unable to convert disk size units", Message: cerr.Error()}
		}
		t.AppendRow([]any{r.name, r.pool, hf.SI(sizeGB) + " GB", r.path})
	}

	t.SortBy([]table.SortBy{
		{Name: "Pool", Mode: table.Asc},
		{Name: "Volume name", Mode: table.Asc},
	})
	t.SetStyle(table.StyleColoredBlackOnYellowWhite)
	t.Style().Color.Header = text.Colors{text.FgBlack, text.Bg256Color(227)}
	t.Style().Format.Header = text.FormatDefault

	// SetRowPainter overrides Row/RowAlternate only when it returns non-nil.
	// Returning nil falls back to the style's alternating colours.
	t.SetRowPainter(table.RowPainterWithAttributes(
		func(row table.Row, attr table.RowAttributes) text.Colors {
			fg := text.Fg256Color(15)
			// Alternating backgrounds
			bg := text.Bg256Color(237)
			if attr.NumberSorted%2 == 0 {
				bg = text.Bg256Color(238)
			}
			return text.Colors{fg, bg}
		},
	))
	t.Render()
	fmt.Println()

	return nil
}
