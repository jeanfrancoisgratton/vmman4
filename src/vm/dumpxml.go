// vmman3 : Écrit par Jean-François Gratton (jean-francois@famillegratton.net)
// src/vmmanagement/dumpxml.go
// 2022-11-05 13:45:39

package vm

import (
	"fmt"
	"os"
	"strings"
	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"
)

// XmlDump() : dumps the vm config in an xml file
// libvirt call: https://pkg.go.dev/libvirt.org/go/libvirt#Domain.GetXMLDesc
// TODO: more robust error handling here...

// GetMigratableDomainXML returns the inactive, secure, migratable XML
// description for an already-resolved domain. It does not change VM state.
func GetMigratableDomainXML(domain *libvirt.Domain) (string, error) {
	return domain.GetXMLDesc(libvirt.DOMAIN_XML_SECURE | libvirt.DOMAIN_XML_INACTIVE | libvirt.DOMAIN_XML_MIGRATABLE)
}

func DumpVmXML(vmname string, xmlfile string) *ce.CustomError {
	var conn *libvirt.Connect
	var err *ce.CustomError

	if !strings.HasSuffix(xmlfile, ".xml") {
		xmlfile += ".xml"
	}

	if err = connection.ResolveConnectionURI(); err != nil {
		return err
	}
	if conn, err = shared.Connect2HVM(); err != nil {
		return err
	}
	defer conn.Close()

	domain, err := shared.GetDomain(conn, vmname)
	if err != nil {
		return err
	}
	defer domain.Free()

	// Shut the VM down, if active
	shared.Wait4Shutdown(domain, vmname)
	data, e := GetMigratableDomainXML(domain)
	if e != nil {
		return &ce.CustomError{Title: "Unable to dump VM XML", Message: e.Error()}
	}

	file, e := os.Create(xmlfile)
	if e != nil {
		return &ce.CustomError{Title: "os.Create() failed: ", Message: e.Error()}
	}
	defer file.Close()
	if _, e := file.WriteString(data); e != nil {
		return &ce.CustomError{Title: "file.WriteString() : Unable to write XML file", Message: e.Error()}
	}
	file.Sync()

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign("Dumped VM " + hftx.Brown(vmname) + " to " + hftx.Brown(xmlfile)))
	}

	return nil
}
