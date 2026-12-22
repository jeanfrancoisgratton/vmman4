// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/storagepool/importxml.go

package storagepool

import (
	"encoding/xml"
	"fmt"
	"strings"

	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"
)

// importPoolXML : just enough of a pool definition to validate the file
// and report on it before handing it over to libvirt.
type importPoolXML struct {
	XMLName xml.Name `xml:"pool"`
	Name    string   `xml:"name"`
}

// ImportPoolXML defines (or redefines) a storage pool from an XML file,
// typically one produced by `pool dumpxml`. The pool is neither built nor
// started, and its autostart flag is not set: use `pool start` afterwards.
//
// If a pool with the same name already exists, libvirt updates its persistent
// definition, provided the UUIDs match (or the XML has no UUID).
// libvirt call: https://pkg.go.dev/libvirt.org/go/libvirt#Connect.StoragePoolDefineXML
func ImportPoolXML(filename string) *ce.CustomError {
	data, path, cerr := shared.ReadXMLFile(filename)
	if cerr != nil {
		return cerr
	}

	var px importPoolXML
	if err := xml.Unmarshal([]byte(data), &px); err != nil {
		return &ce.CustomError{Title: "Invalid pool XML in " + path, Message: err.Error()}
	}
	poolName := strings.TrimSpace(px.Name)
	if poolName == "" {
		return &ce.CustomError{Title: "Invalid pool XML in " + path, Message: "the <pool> element has no <name>"}
	}

	if cerr = connection.ResolveConnectionURI(); cerr != nil {
		return cerr
	}
	conn, cerr := shared.Connect2HVM()
	if cerr != nil {
		return cerr
	}
	defer conn.Close()

	// Is this a new pool, or an update of an existing one ?
	existed, wasActive := false, false
	if p, err := conn.LookupStoragePoolByName(poolName); err == nil {
		existed = true
		wasActive, _ = p.IsActive()
		p.Free()
	}

	pool, err := conn.StoragePoolDefineXML(data, libvirt.STORAGE_POOL_DEFINE_VALIDATE)
	if err != nil {
		return &ce.CustomError{Title: "Cannot define pool " + poolName + " from " + path, Message: err.Error()}
	}
	defer pool.Free()

	if !shared.QuietOutput {
		action := " defined from "
		if existed {
			action = " redefined from "
		}
		fmt.Println(hftx.EnabledSign("Pool " + hftx.Gold(poolName) + hftx.Green(action) + hftx.Gold(path)))
		if wasActive {
			fmt.Println(hftx.InfoSign("Pool " + poolName + " is active: the new definition takes effect once it is stopped and restarted"))
		} else {
			fmt.Println(hftx.InfoSign("The pool is not started; use: vmman pool start " + poolName))
		}
	}
	return nil
}
