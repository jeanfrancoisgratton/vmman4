// vmman4
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original filename: src/snapshot/importxml.go
// Original timestamp : 2026.12.03 18:38:11

package snapshot

import (
	"fmt"
	"os"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"

	"vmman4/connection"
	"vmman4/shared"
)

// ApplySnapshotXML redefines an existing snapshot from its XML definition.
// The actual disk snapshot must already exist in the VM's disk image.
//
// If isCurrent is true, the imported snapshot is also designated as current.
// Snapshots should be imported parent-first.
func ApplySnapshotXML(vmname, filename string, isCurrent ...bool) *ce.CustomError {
	if len(isCurrent) > 1 {
		return &ce.CustomError{Title: "Invalid arguments", Message: "Only one current-snapshot designation may be specified"}
	}

	data, err := os.ReadFile(filename)
	if err != nil {
		return &ce.CustomError{Title: "Cannot read snapshot XML file " + filename, Message: err.Error()}
	}
	if _, _, err := parseSnapshotDefinition(string(data)); err != nil {
		return &ce.CustomError{Title: "Invalid snapshot XML", Message: err.Error()}
	}

	if cerr := connection.ResolveConnectionURI(); cerr != nil {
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

	// Snapshot metadata operations follow the existing vmman shutdown policy.
	shared.Wait4Shutdown(domain, vmname)

	current := len(isCurrent) == 1 && isCurrent[0]
	snapname, err := RedefineSnapshotXML(domain, string(data), current)
	if err != nil {
		return &ce.CustomError{Title: "Cannot import snapshot into " + vmname, Message: err.Error()}
	}

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign(
			"Snapshot " + hftx.Gold(snapname) +
				hftx.Green(" metadata imported into ") +
				hftx.Gold(vmname),
		))
	}
	return nil
}
