// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/storagepool/dumpxml.go

package storagepool

import (
	"fmt"
	"os"
	"strings"

	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
)

// DumpPoolXML writes a storage pool's XML description to xmlfile.
// The pool state is left untouched; it works on active and inactive pools alike.
// libvirt call: https://pkg.go.dev/libvirt.org/go/libvirt#StoragePool.GetXMLDesc
func DumpPoolXML(poolName string, xmlfile string) *ce.CustomError {
	if !strings.HasSuffix(xmlfile, ".xml") {
		xmlfile += ".xml"
	}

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
		return &ce.CustomError{Title: "DumpPoolXML: pool " + poolName + " not found", Message: perr.Error()}
	}
	defer pool.Free()

	data, xerr := pool.GetXMLDesc(0)
	if xerr != nil {
		return &ce.CustomError{Title: "DumpPoolXML: unable to get XML for pool " + poolName, Message: xerr.Error()}
	}

	if werr := os.WriteFile(xmlfile, []byte(data), 0644); werr != nil {
		return &ce.CustomError{Title: "DumpPoolXML: unable to write " + xmlfile, Message: werr.Error()}
	}

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign("Dumped pool " + hftx.Brown(poolName) + " to " + hftx.Brown(xmlfile)))
	}
	return nil
}
