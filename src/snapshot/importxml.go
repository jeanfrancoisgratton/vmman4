// vmman4
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original filename: src/snapshot/importxml.go
// Original timestamp : 2026.12.03 18:38:11

package snapshot

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"strings"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"

	"vmman4/connection"
	"vmman4/shared"
)

// snapshotDefinition is used to validate the snapshot identity and parent.

// ApplySnapshotXML : redefines an existing snapshot from its XML definition.
// The actual disk snapshot must already exist in the VM's disk image.
//
// If isCurrent is true, the imported snapshot is also designated as current.
// Snapshots should be imported parent-first.
func ApplySnapshotXML(vmname, filename string, isCurrent ...bool) *ce.CustomError {
	// Read the XML definition
	data, err := os.ReadFile(filename)
	if err != nil {
		return &ce.CustomError{
			Title:   "Cannot read snapshot XML file " + filename,
			Message: err.Error(),
		}
	}

	// Validate the XML structure
	var definition snapshotDefinition
	if err = xml.Unmarshal(data, &definition); err != nil {
		return &ce.CustomError{
			Title:   "Invalid snapshot XML",
			Message: err.Error(),
		}
	}

	snapname := strings.TrimSpace(definition.Name)
	parentname := strings.TrimSpace(definition.Parent.Name)

	if definition.XMLName.Local != "domainsnapshot" || snapname == "" {
		return &ce.CustomError{
			Title:   "Invalid snapshot XML",
			Message: "The document must define a domainsnapshot with a non-empty name",
		}
	}

	if parentname == snapname {
		return &ce.CustomError{
			Title:   "Invalid snapshot XML",
			Message: "A snapshot cannot be its own parent",
		}
	}

	if len(isCurrent) > 1 {
		return &ce.CustomError{
			Title:   "Invalid arguments",
			Message: "Only one current-snapshot designation may be specified",
		}
	}

	// Resolve the libvirt connection
	var cerr *ce.CustomError

	if cerr = connection.ResolveConnectionURI(); cerr != nil {
		return cerr
	}

	conn, cerr := shared.Connect2HVM()
	if cerr != nil {
		return cerr
	}
	defer conn.Close()

	// Retrieve the VM domain
	domain, cerr := shared.GetDomain(conn, vmname)
	if cerr != nil {
		return cerr
	}
	defer domain.Free()

	// Snapshot metadata operations follow the existing vmman shutdown policy.
	shared.Wait4Shutdown(domain, vmname)

	// If a parent is specified, ensure it has already been imported.
	if parentname != "" {
		parent, lookupErr := domain.SnapshotLookupByName(parentname, 0)
		if lookupErr != nil {
			return &ce.CustomError{
				Title: "Snapshot parent not found",
				Message: fmt.Sprintf(
					"Snapshot %q must exist before importing %q: %s",
					parentname, snapname, lookupErr.Error(),
				),
			}
		}
		parent.Free()
	}

	// Redefine snapshot metadata without creating or deleting disk snapshots.
	flags := libvirt.DOMAIN_SNAPSHOT_CREATE_REDEFINE

	// Optionally designate this snapshot as the current one.
	if len(isCurrent) == 1 && isCurrent[0] {
		flags |= libvirt.DOMAIN_SNAPSHOT_CREATE_CURRENT
	}

	created, err := domain.CreateSnapshotXML(string(data), flags)
	if err != nil {
		var lverr libvirt.Error
		if errors.As(err, &lverr) {
			return &ce.CustomError{
				Title:   "Cannot import snapshot " + snapname + " into " + vmname,
				Message: lverr.Message,
			}
		}
		return &ce.CustomError{
			Title:   "Cannot import snapshot " + snapname + " into " + vmname,
			Message: err.Error(),
		}
	}
	defer created.Free()

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign(
			"Snapshot " + hftx.Gold(snapname) +
				hftx.Green(" metadata imported into ") +
				hftx.Gold(vmname),
		))
	}

	return nil
}
