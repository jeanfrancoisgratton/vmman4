// vmman4
// Written by J.F. Gratton (jean-francois@famillegratton.net)
// Original filename : src/snapshot/types.go
// original timestamp : 2026/05/31 15:00:31

package snapshot

import "encoding/xml"

var SnapRmWithChildren bool
var SnapRmOnlyChildren bool
var SnapCreateDescription string
var SnapDumpXMLFile string
var SnapLsAsTree bool
var SnapDumpFullTree bool

// Snapshot XML definitions
type ParentElement struct {
	XMLName    xml.Name `xml:"parent"`
	ParentName string   `xml:"name"`
}
type SnapshotXMLstruct struct {
	SnapshotName    string        `xml:"name"`
	CreationTime    int64         `xml:"creationTime"`
	Parent          ParentElement `xml:"parent"`
	CurrentSnapshot bool
}

// SnapshotDefinition contains a snapshot's XML and the metadata needed to
// preserve its hierarchy and current designation during export/import.
type SnapshotDefinition struct {
	Name    string
	Parent  string
	XML     string
	Current bool
}

// domainSnapshotCreate : minimal XML payload accepted by Domain.CreateSnapshotXML()
type domainSnapshotCreate struct {
	XMLName     xml.Name `xml:"domainsnapshot"`
	Name        string   `xml:"name"`
	Description string   `xml:"description,omitempty"`
}

// snapTreeNode : one node of the parent/child snapshot hierarchy
type snapTreeNode struct {
	name     string
	current  bool
	children []*snapTreeNode
}

// snapshotDefinition is the subset of a libvirt snapshot document needed to
// validate its identity and parent before passing the original XML to libvirt.
type snapshotDefinition struct {
	XMLName xml.Name `xml:"domainsnapshot"`
	Name    string   `xml:"name"`
	Parent  struct {
		Name string `xml:"name"`
	} `xml:"parent"`
}
