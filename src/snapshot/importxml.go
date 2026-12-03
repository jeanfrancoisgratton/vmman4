// vmman4
// Written by J.F. Gratton <jean-francois@famillegratton.net>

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

// ApplySnapshotXML : defines a snapshot on vmname from filename.
// If a snapshot with the same name already exists, it and its descendants
// are deleted before the supplied definition is applied.
func ApplySnapshotXML(vmname, filename string) *ce.CustomError {
	data, err := os.ReadFile(filename)
	if err != nil {
		return &ce.CustomError{Title: "Cannot read snapshot XML file " + filename, Message: err.Error()}
	}

	var definition snapshotDefinition
	if err = xml.Unmarshal(data, &definition); err != nil {
		return &ce.CustomError{Title: "Invalid snapshot XML", Message: err.Error()}
	}
	if definition.XMLName.Local != "domainsnapshot" || strings.TrimSpace(definition.Name) == "" {
		return &ce.CustomError{Title: "Invalid snapshot XML", Message: "The document must define a domainsnapshot with a non-empty name"}
	}
	if definition.Parent.Name == definition.Name {
		return &ce.CustomError{Title: "Invalid snapshot XML", Message: "A snapshot cannot be its own parent"}
	}

	var cerr *ce.CustomError
	if cerr = connection.ResolveConnectionURI(); cerr != nil {
		return cerr
	}
	conn, cerr := shared.Connect2HVM()
	if cerr != nil {
		return cerr
	}
	defer conn.Close()

	domain, cerr := shared.GetDomain(conn, vmname)
	if cerr != nil {
		return cerr
	}
	defer domain.Free()

	// Snapshot metadata changes are performed with the VM shut down, matching
	// the policy used by CreateSnapshot and RemoveSnapshot.
	shared.Wait4Shutdown(domain, vmname)

	snapshots, err := domain.ListAllSnapshots(0)
	if err != nil {
		return &ce.CustomError{Title: "Unable to list snapshots", Message: err.Error()}
	}
	defer func() {
		for i := range snapshots {
			snapshots[i].Free()
		}
	}()

	// Replacing a snapshot also removes its descendants. Otherwise, existing
	// children could retain a parent relationship to the replaced definition.
	for i := range snapshots {
		name, nameErr := snapshots[i].GetName()
		if nameErr != nil {
			return &ce.CustomError{Title: "Unable to read snapshot name", Message: nameErr.Error()}
		}
		if name != definition.Name {
			continue
		}
		if err = snapshots[i].Delete(libvirt.DOMAIN_SNAPSHOT_DELETE_CHILDREN); err != nil {
			var lverr libvirt.Error
			if errors.As(err, &lverr) {
				return &ce.CustomError{Title: "Cannot replace existing snapshot " + definition.Name, Message: lverr.Message}
			}
			return &ce.CustomError{Title: "Cannot replace existing snapshot " + definition.Name, Message: err.Error()}
		}
		break
	}

	// A parent named in the XML must already exist on this VM. Parent-first
	// application therefore supports restoring a tree from its exported files.
	if parentName := strings.TrimSpace(definition.Parent.Name); parentName != "" {
		parent, lookupErr := domain.SnapshotLookupByName(parentName, 0)
		if lookupErr != nil {
			return &ce.CustomError{Title: "Snapshot parent not found", Message: fmt.Sprintf("Snapshot %q must exist before importing %q: %s", parentName, definition.Name, lookupErr.Error())}
		}
		parent.Free()
	}

	created, err := domain.CreateSnapshotXML(string(data), 0)
	if err != nil {
		var lverr libvirt.Error
		if errors.As(err, &lverr) {
			return &ce.CustomError{Title: "Cannot apply snapshot " + definition.Name + " to " + vmname, Message: lverr.Message}
		}
		return &ce.CustomError{Title: "Cannot apply snapshot " + definition.Name + " to " + vmname, Message: err.Error()}
	}
	created.Free()

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign("Snapshot " + hftx.Gold(definition.Name) + hftx.Green(" applied to ") + hftx.Gold(vmname)))
	}
	return nil
}
