// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/vm/importxml.go

package vm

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

// importDomainXML : just enough of a domain definition to validate the file
// and report on it before handing it over to libvirt.
type importDomainXML struct {
	XMLName xml.Name `xml:"domain"`
	Name    string   `xml:"name"`
}

// ImportVmXML defines (or redefines) a VM from an XML file, typically one
// produced by `vm dumpxml`. The VM is not started.
//
// If a VM with the same name already exists, libvirt updates its persistent
// definition, provided the UUIDs match (or the XML has no UUID); on a running
// VM, the new definition takes effect on its next cold boot.
// The disks referenced by the XML are not checked nor created.
// libvirt call: https://pkg.go.dev/libvirt.org/go/libvirt#Connect.DomainDefineXMLFlags
func ImportVmXML(filename string) *ce.CustomError {
	data, path, cerr := shared.ReadXMLFile(filename)
	if cerr != nil {
		return cerr
	}

	var dx importDomainXML
	if err := xml.Unmarshal([]byte(data), &dx); err != nil {
		return &ce.CustomError{Title: "Invalid VM XML in " + path, Message: err.Error()}
	}
	vmname := strings.TrimSpace(dx.Name)
	if vmname == "" {
		return &ce.CustomError{Title: "Invalid VM XML in " + path, Message: "the <domain> element has no <name>"}
	}

	if cerr = connection.ResolveConnectionURI(); cerr != nil {
		return cerr
	}
	conn, cerr := shared.Connect2HVM()
	if cerr != nil {
		return cerr
	}
	defer conn.Close()

	// Is this a new VM, or an update of an existing one ?
	existed, wasActive := false, false
	if dom, err := conn.LookupDomainByName(vmname); err == nil {
		existed = true
		wasActive, _ = dom.IsActive()
		dom.Free()
	}

	dom, err := conn.DomainDefineXMLFlags(data, libvirt.DOMAIN_DEFINE_VALIDATE)
	if err != nil {
		return &ce.CustomError{Title: "Cannot define VM " + vmname + " from " + path, Message: err.Error()}
	}
	defer dom.Free()

	if !shared.QuietOutput {
		action := " defined from "
		if existed {
			action = " redefined from "
		}
		fmt.Println(hftx.EnabledSign("VM " + hftx.Gold(vmname) + hftx.Green(action) + hftx.Gold(path)))
		if wasActive {
			fmt.Println(hftx.InfoSign("VM " + vmname + " is running: the new definition takes effect on its next cold boot"))
		}
	}
	return nil
}
