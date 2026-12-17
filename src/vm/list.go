// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/inventory/list.go
// Original timestamp: 2026/05/22 07:54:46

package vm

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hf "github.com/jeanfrancoisgratton/helperFunctions/v5"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
	"libvirt.org/go/libvirt"
)

func ListVMs() *ce.CustomError {
	var (
		vmspecs []vmInfo
		conn    *libvirt.Connect
		err     *ce.CustomError
	)

	if err = connection.ResolveConnectionURI(); err != nil {
		return err
	}
	if conn, err = shared.Connect2HVM(); err != nil {
		return err
	}
	defer conn.Close()

	if vmspecs, err = collectInfo(conn); err != nil {
		return err
	}

	hypervisor := ""
	if strings.HasPrefix(shared.ConnectURI, "qemu:///") {
		hypervisor = "local"
	} else {
		n := strings.Index(shared.ConnectURI, "@") + 1
		hypervisor = strings.TrimSuffix(shared.ConnectURI[n:], "/system")
	}

	//fmt.Println()
	fmt.Println(fmt.Sprintf("\n%s domains found on hypervisor %s\n",
		hftx.Green(strconv.Itoa(len(vmspecs))), hftx.Green(hypervisor)))

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"ID", "VM name", "State", "vMem", "vCPUs", "Snapshots", "Current snapshot", "Disks", "Interface", "IP addr"})

	for _, vmspec := range vmspecs {
		sID := fmt.Sprintf("%04d", vmspec.viId)
		diskSize, derr := hf.BytesToUnit(vmspec.viDiskTotalSize, 'g', 2)
		if derr != nil {
			return &ce.CustomError{Title: "Unable to convert disk size units", Message: derr.Error()}
		}
		sDisks := fmt.Sprintf("%d (%s GB)", vmspec.viDiskCount, diskSize)
		t.AppendRow([]any{sID, vmspec.viName, vmspec.viState, vmspec.viMem, vmspec.viCpu,
			vmspec.viSnapshots, vmspec.viCurrentSnapshot, sDisks, vmspec.viInterfaceName, vmspec.viIPaddress})
	}

	t.SortBy([]table.SortBy{
		{Name: "ID", Mode: table.Asc},
		{Name: "VM name", Mode: table.Asc},
	})

	//vmlistStyle := table.StyleColoredBlackOnYellowWhite
	//vmlistStyle := table.StyleRounded
	t.SetStyle(table.StyleColoredBlackOnYellowWhite)
	t.Style().Color.Header = text.Colors{text.FgHiWhite, text.Bg256Color(88)}
	t.Style().Format.Header = text.FormatDefault

	// Stretch table to terminal width: cap at terminal width; "VM name"
	// absorbs any leftover space since it's the most variable column.
	tw := shared.TermWidth()
	t.Style().Size.WidthMax = tw
	t.SetColumnConfigs([]table.ColumnConfig{
		{Name: "VM name", WidthMin: 16, WidthMax: tw / 3},
	})

	// SetRowPainter overrides Row/RowAlternate only when it returns non-nil.
	// Returning nil falls back to the style's alternating colours.
	t.SetRowPainter(table.RowPainterWithAttributes(
		func(row table.Row, attr table.RowAttributes) text.Colors {
			fg := text.Fg256Color(0)
			// Alternating backgrounds
			bg := text.Bg256Color(252)
			if attr.NumberSorted%2 == 0 {
				bg = text.Bg256Color(254)
			}
			// VM state foreground
			switch row[2] {
			case "Running":
				fg = text.Fg256Color(28)
			case "Crashed":
				fg = text.Fg256Color(124)
			case "Blocked", "Suspended", "Paused":
				fg = text.Fg256Color(58)
			}

			return text.Colors{fg, bg}
		},
	))

	t.Render()
	fmt.Println()
	return nil
}

// GetVMlist : Returns all domains (active + inactive) on the hypervisor.
// Moved here from inventory to break the vm -> inventory import cycle.
func GetVMlist() ([]libvirt.Domain, *ce.CustomError) {
	if cerr := connection.ResolveConnectionURI(); cerr != nil {
		return nil, cerr
	}
	conn, cerr := shared.Connect2HVM()
	if cerr != nil {
		return nil, cerr
	}
	defer conn.Close()

	return listDomains(conn)
}

// listDomains : Returns all domains (active + inactive) using an already-open connection.
func listDomains(conn *libvirt.Connect) ([]libvirt.Domain, *ce.CustomError) {
	doms, err := conn.ListAllDomains(libvirt.CONNECT_LIST_DOMAINS_ACTIVE | libvirt.CONNECT_LIST_DOMAINS_INACTIVE)
	if err != nil {
		return nil, &ce.CustomError{Title: "Error listing domains", Message: err.Error()}
	}
	return doms, nil
}
