// vmman4
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original filename: src/snapshot/dumpxml.go
// Original timestamp : 2026.09.13 16:00:00

package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"
)

// DumpSnapshotXML : dumps a snapshot's XML description, to stdout or to filename if provided
func DumpSnapshotXML(vmname, sname, filename string) *ce.CustomError {
	var cerr *ce.CustomError
	var conn *libvirt.Connect
	var domain *libvirt.Domain

	if cerr = connection.ResolveConnectionURI(); cerr != nil {
		return cerr
	}
	if conn, cerr = shared.Connect2HVM(); cerr != nil {
		return cerr
	}
	defer conn.Close()

	if domain, cerr = shared.GetDomain(conn, vmname); cerr != nil {
		return cerr
	}
	defer domain.Free()
	numsnap, _ := domain.SnapshotNum(0)
	if numsnap == 0 {
		return &ce.CustomError{Fatality: ce.NotAnError, Message: "Snapshot number is zero"}
	}
	// -t always exports the complete hierarchy, beginning at its root nodes.
	if SnapDumpFullTree {
		return dumpSnapshotTree(domain, filename)
	}
	// no snapshot name were provided, we'll use the current snapshot
	if sname == "" {
		if sname, cerr = GetCurrentSnapshotName(conn, vmname); cerr != nil {
			return cerr
		}
	}

	snapshot, err := domain.SnapshotLookupByName(sname, 0)
	if err != nil {
		var lverr libvirt.Error
		if errors.As(err, &lverr) {
			if strings.HasPrefix(lverr.Message, "Domain snapshot not found") {
				return &ce.CustomError{Title: "Snapshot not found",
					Message: "No snapshot named " + hftx.Bold(hftx.Red(sname)) + " exists for " + hftx.Bold(hftx.Red(vmname))}
			}
			return &ce.CustomError{Title: "snapshot.DumpSnapshotXML() failure", Message: lverr.Message}
		}
		return &ce.CustomError{Title: "snapshot.DumpSnapshotXML() failure", Message: err.Error()}
	}
	defer snapshot.Free()

	data, err := snapshot.GetXMLDesc(0)
	if err != nil {
		return &ce.CustomError{Title: "Cannot dump XML for snapshot " + sname, Message: err.Error()}
	}

	if filename == "" {
		fmt.Println(data)
		return nil
	}

	if !strings.HasSuffix(filename, ".xml") {
		filename += ".xml"
	}
	file, e := os.Create(filename)
	if e != nil {
		return &ce.CustomError{Title: "os.Create() failed", Message: e.Error()}
	}
	defer file.Close()
	if _, e = file.WriteString(data); e != nil {
		return &ce.CustomError{Title: "file.WriteString() : Unable to write XML file", Message: e.Error()}
	}
	file.Sync()

	fmt.Println(hftx.EnabledSign("Snapshot " + hftx.Gold(sname) + " XML dumped to " + hftx.Gold(filename)))
	return nil
}

// dumpSnapshotTree : dumps every snapshot XML definition in parent-before-child order.
// When filename is supplied, it is treated as an output directory and one XML file
// is written per snapshot. Otherwise, the XML documents are written to stdout.
func dumpSnapshotTree(domain *libvirt.Domain, directory string) *ce.CustomError {
	definitions, err := ExportSnapshotDefinitions(domain)
	if err != nil {
		return &ce.CustomError{Title: "Unable to export snapshot XML", Message: err.Error()}
	}
	ordered, err := OrderSnapshotDefinitions(definitions)
	if err != nil {
		return &ce.CustomError{Title: "Invalid snapshot hierarchy", Message: err.Error()}
	}

	if directory != "" {
		if err := os.MkdirAll(directory, 0755); err != nil {
			return &ce.CustomError{Title: "Cannot create snapshot XML directory", Message: err.Error()}
		}
		for i, definition := range ordered {
			filename := filepath.Join(directory, fmt.Sprintf("%03d-%s.xml", i+1, safeSnapshotFilename(definition.Name)))
			if err := os.WriteFile(filename, []byte(definition.XML), 0644); err != nil {
				return &ce.CustomError{Title: "Cannot write snapshot XML file " + filename, Message: err.Error()}
			}
			fmt.Println(hftx.EnabledSign("Snapshot " + hftx.Gold(definition.Name) + " XML dumped to " + hftx.Gold(filename)))
		}
		return nil
	}

	for _, definition := range ordered {
		fmt.Printf("<!-- Snapshot: %s -->\\n%s\\n\\n", definition.Name, definition.XML)
	}
	return nil
}

// safeSnapshotFilename prevents snapshot names from escaping the output directory.
func safeSnapshotFilename(name string) string {
	name = filepath.Base(name)
	name = strings.NewReplacer("/", "_", "\\", "_", ":", "_", "\x00", "_").Replace(name)
	if name == "" || name == "." {
		return "snapshot"
	}
	return name
}
