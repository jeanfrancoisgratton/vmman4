// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>

package snapshot

import (
	"encoding/xml"
	"fmt"
	"strings"

	"libvirt.org/go/libvirt"
)

// ExportSnapshotDefinitions retrieves every snapshot's XML, parent, and
// current designation from an already-resolved domain.
func ExportSnapshotDefinitions(domain *libvirt.Domain) ([]SnapshotDefinition, error) {
	snapshots, err := domain.ListAllSnapshots(0)
	if err != nil {
		return nil, err
	}
	defer func() {
		for i := range snapshots {
			_ = snapshots[i].Free()
		}
	}()

	definitions := make([]SnapshotDefinition, 0, len(snapshots))
	seen := make(map[string]bool, len(snapshots))
	currentCount := 0

	for i := range snapshots {
		name, err := snapshots[i].GetName()
		if err != nil {
			return nil, fmt.Errorf("cannot read snapshot name: %w", err)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate snapshot name %q", name)
		}
		seen[name] = true

		data, err := snapshots[i].GetXMLDesc(0)
		if err != nil {
			return nil, fmt.Errorf("cannot export snapshot %q XML: %w", name, err)
		}
		var metadata SnapshotXMLstruct
		if err := xml.Unmarshal([]byte(data), &metadata); err != nil {
			return nil, fmt.Errorf("cannot parse snapshot %q XML: %w", name, err)
		}
		if metadata.SnapshotName != name {
			return nil, fmt.Errorf("snapshot name mismatch: libvirt returned %q but XML defines %q", name, metadata.SnapshotName)
		}

		current, err := snapshots[i].IsCurrent(0)
		if err != nil {
			return nil, fmt.Errorf("cannot determine whether snapshot %q is current: %w", name, err)
		}
		if current {
			currentCount++
		}
		definitions = append(definitions, SnapshotDefinition{
			Name: name, Parent: metadata.Parent.ParentName, XML: data, Current: current,
		})
	}
	if currentCount > 1 {
		return nil, fmt.Errorf("more than one snapshot is marked current")
	}
	return definitions, nil
}

// OrderSnapshotDefinitions returns snapshot definitions in deterministic
// parent-before-child order, rejecting missing parents and hierarchy cycles.
func OrderSnapshotDefinitions(definitions []SnapshotDefinition) ([]SnapshotDefinition, error) {
	byName := make(map[string]SnapshotDefinition, len(definitions))
	metadata := make([]SnapshotXMLstruct, 0, len(definitions))
	for _, definition := range definitions {
		if definition.Name == "" {
			return nil, fmt.Errorf("snapshot has an empty name")
		}
		if _, exists := byName[definition.Name]; exists {
			return nil, fmt.Errorf("duplicate snapshot name %q", definition.Name)
		}
		byName[definition.Name] = definition
		metadata = append(metadata, SnapshotXMLstruct{
			SnapshotName: definition.Name,
			Parent:       ParentElement{ParentName: definition.Parent},
		})
	}
	for _, definition := range definitions {
		if definition.Parent != "" {
			if _, exists := byName[definition.Parent]; !exists {
				return nil, fmt.Errorf("snapshot %q references missing parent %q", definition.Name, definition.Parent)
			}
		}
	}

	// Reuse the same sorted snapshot forest builder used by snapshot listing
	// and XML tree dumping, then flatten it in parent-before-child order.
	roots := buildSnapshotForest(metadata)
	ordered := make([]SnapshotDefinition, 0, len(definitions))
	var walk func([]*snapTreeNode)
	walk = func(nodes []*snapTreeNode) {
		for _, node := range nodes {
			ordered = append(ordered, byName[node.name])
			walk(node.children)
		}
	}
	walk(roots)
	if len(ordered) != len(definitions) {
		return nil, fmt.Errorf("snapshot hierarchy contains a cycle")
	}
	return ordered, nil
}

// parseSnapshotDefinition validates the identity and parent in snapshot XML.
func parseSnapshotDefinition(data string) (string, string, error) {
	var definition snapshotDefinition
	if err := xml.Unmarshal([]byte(data), &definition); err != nil {
		return "", "", fmt.Errorf("invalid snapshot XML: %w", err)
	}
	name := strings.TrimSpace(definition.Name)
	parentName := strings.TrimSpace(definition.Parent.Name)
	if definition.XMLName.Local != "domainsnapshot" || name == "" {
		return "", "", fmt.Errorf("snapshot XML must define a domainsnapshot with a non-empty name")
	}
	if parentName == name {
		return "", "", fmt.Errorf("snapshot %q cannot be its own parent", name)
	}
	return name, parentName, nil
}

// RedefineSnapshotXML imports snapshot metadata into an existing, shut-off
// domain. The corresponding disk snapshot must already exist in its image.
func RedefineSnapshotXML(domain *libvirt.Domain, data string, isCurrent bool) (string, error) {
	name, parentName, err := parseSnapshotDefinition(data)
	if err != nil {
		return "", err
	}
	if parentName != "" {
		parent, err := domain.SnapshotLookupByName(parentName, 0)
		if err != nil {
			return "", fmt.Errorf("parent snapshot %q must exist before importing %q: %w", parentName, name, err)
		}
		_ = parent.Free()
	}

	flags := libvirt.DOMAIN_SNAPSHOT_CREATE_REDEFINE
	if isCurrent {
		flags |= libvirt.DOMAIN_SNAPSHOT_CREATE_CURRENT
	}
	created, err := domain.CreateSnapshotXML(data, flags)
	if err != nil {
		return "", fmt.Errorf("cannot import snapshot %q: %w", name, err)
	}
	_ = created.Free()
	return name, nil
}
