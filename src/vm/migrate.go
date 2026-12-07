// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>

package vm

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"
)

type migrationDomainXML struct {
	Name string `xml:"name"`
	OS   struct {
		NVRAM *struct{} `xml:"nvram"`
	} `xml:"os"`
	Devices struct {
		HostDevices []struct{} `xml:"hostdev"`
		TPMDevices  []struct{} `xml:"tpm"`
		Interfaces  []struct {
			Source struct {
				Network string `xml:"network,attr"`
			} `xml:"source"`
		} `xml:"interface"`
		Disks []struct {
			Device string `xml:"device,attr"`
			Type   string `xml:"type,attr"`
			Driver struct {
				Type string `xml:"type,attr"`
			} `xml:"driver"`
			Source struct {
				File string `xml:"file,attr"`
			} `xml:"source"`
			BackingStore *struct {
				Source struct {
					File string `xml:"file,attr"`
					Dev  string `xml:"dev,attr"`
				} `xml:"source"`
				BackingStore *struct {
					Source struct {
						File string `xml:"file,attr"`
						Dev  string `xml:"dev,attr"`
					} `xml:"source"`
				} `xml:"backingStore"`
			} `xml:"backingStore"`
		} `xml:"disk"`
	} `xml:"devices"`
}

type migrationSnapshotXML struct {
	Name   string `xml:"name"`
	Parent struct {
		Name string `xml:"name"`
	} `xml:"parent"`
}

type migrationSnapshot struct {
	name    string
	parent  string
	xml     string
	current bool
}

type migrationDisk struct {
	sourcePath string
	poolName   string
	volumeName string
	format     string
	capacity   uint64
	sourceVol  *libvirt.StorageVol
	destVol    *libvirt.StorageVol
}

// MigrateVM performs an offline, cross-hypervisor move. Disk images are copied
// byte-for-byte through libvirt streams; qcow2 internal snapshots therefore
// remain embedded in the copied image.
func MigrateVM(destinationConnection, sourceVM, destinationPool, destinationVM string) *ce.CustomError {
	fail := func(title string, err error) *ce.CustomError {
		return &ce.CustomError{Title: title, Message: err.Error()}
	}
	if destinationVM == "" {
		destinationVM = sourceVM
	}
	if destinationConnection == "" || sourceVM == "" || destinationVM == "" {
		return &ce.CustomError{Title: "Invalid migration arguments"}
	}

	if err := connection.ResolveConnectionURI(); err != nil {
		return err
	}
	sourceURI := shared.ConnectURI
	destURI, err := connection.ConnectionURI(destinationConnection)
	if err != nil {
		return fail("Unable to resolve destination connection", err)
	}
	if sameHypervisorURI(sourceURI, destURI) {
		return &ce.CustomError{Title: "Source and destination are the same hypervisor", Message: "vmman migration only supports moves between distinct hypervisors"}
	}

	sourceConn, cerr := shared.Connect2HVM()
	if cerr != nil {
		return cerr
	}
	defer sourceConn.Close()

	destConn, err := libvirt.NewConnect(destURI)
	if err != nil {
		return fail("Unable to connect to destination hypervisor", err)
	}
	defer destConn.Close()

	srcDomain, err := sourceConn.LookupDomainByName(sourceVM)
	if err != nil {
		return fail("Source VM not found: "+sourceVM, err)
	}
	defer srcDomain.Free()
	sourceWasActive, err := srcDomain.IsActive()
	if err != nil {
		return fail("Unable to determine source VM state", err)
	}

	if _, err := destConn.LookupDomainByName(destinationVM); err == nil {
		return &ce.CustomError{Title: "Destination VM already exists", Message: destinationVM}
	}
	sourceUUID, err := srcDomain.GetUUIDString()
	if err != nil {
		return fail("Unable to read source VM UUID", err)
	}
	if existing, e := destConn.LookupDomainByUUIDString(sourceUUID); e == nil {
		name, _ := existing.GetName()
		_ = existing.Free()
		return &ce.CustomError{Title: "Destination UUID collision", Message: fmt.Sprintf("UUID %s is already assigned to destination VM %q", sourceUUID, name)}
	}
	managedSave, err := srcDomain.HasManagedSaveImage(0)
	if err != nil {
		return fail("Unable to check managed-save state", err)
	}
	if managedSave {
		return &ce.CustomError{Title: "VM has a managed-save image", Message: "Restore or remove the managed-save image before migrating this VM"}
	}

	persistent, err := srcDomain.IsPersistent()
	if err != nil {
		return fail("Unable to determine whether the source VM is persistent", err)
	}
	if !persistent {
		return &ce.CustomError{Title: "Transient VMs cannot be migrated", Message: "The source VM must have a persistent libvirt definition"}
	}

	domainXML, err := srcDomain.GetXMLDesc(libvirt.DOMAIN_XML_INACTIVE | libvirt.DOMAIN_XML_SECURE)
	if err != nil {
		return fail("Unable to read inactive source domain XML", err)
	}
	var parsed migrationDomainXML
	if err := xml.Unmarshal([]byte(domainXML), &parsed); err != nil {
		return fail("Unable to parse source domain XML", err)
	}
	if parsed.Name != sourceVM {
		return &ce.CustomError{Title: "Source domain XML name mismatch", Message: parsed.Name}
	}
	if parsed.OS.NVRAM != nil {
		return &ce.CustomError{Title: "Unsupported VM firmware state", Message: "This VM uses a separate NVRAM file. Migration currently supports disk volumes and internal qcow2 snapshots only; NVRAM transfer is not implemented."}
	}
	if len(parsed.Devices.HostDevices) > 0 {
		return &ce.CustomError{Title: "Unsupported host device configuration", Message: "The VM has hostdev devices that cannot be assumed to exist on the destination hypervisor."}
	}
	if len(parsed.Devices.TPMDevices) > 0 {
		return &ce.CustomError{Title: "Unsupported TPM state", Message: "The VM uses a virtual TPM whose persistent state is stored outside its disk images; TPM state transfer is not implemented."}
	}
	for _, iface := range parsed.Devices.Interfaces {
		if iface.Source.Network == "" {
			continue
		}
		network, e := destConn.LookupNetworkByName(iface.Source.Network)
		if e != nil {
			return fail("Destination network not found: "+iface.Source.Network, e)
		}
		_ = network.Free()
	}

	snapshots, err := exportMigrationSnapshots(srcDomain)
	if err != nil {
		return fail("Unable to export source snapshot metadata", err)
	}

	disks, pathMap, err := prepareMigrationDisks(sourceConn, destConn, parsed, sourceVM, destinationVM, destinationPool, len(snapshots) > 0)
	if err != nil {
		return fail("Migration storage preflight failed", err)
	}
	defer func() {
		for i := range disks {
			if disks[i].sourceVol != nil {
				_ = disks[i].sourceVol.Free()
			}
		}
	}()
	createdDest := make([]*libvirt.StorageVol, 0, len(disks))
	rollbackVolumes := func() {
		for i := len(createdDest) - 1; i >= 0; i-- {
			_ = createdDest[i].Delete(0)
			_ = createdDest[i].Free()
		}
	}
	migrationCommitted := false
	defer func() {
		if !migrationCommitted {
			rollbackVolumes()
			if sourceWasActive {
				active, _ := srcDomain.IsActive()
				if !active {
					if restartErr := srcDomain.Create(); restartErr != nil && !shared.QuietOutput {
						fmt.Printf("WARNING: migration failed and the source VM could not be restarted: %v\n", restartErr)
					}
				}
			}
		}
	}()

	// All destination and storage preflight checks have passed. Stop the
	// source before reading any disk bytes.
	shared.Wait4Shutdown(srcDomain, sourceVM)
	active, err := srcDomain.IsActive()
	if err != nil {
		return fail("Unable to determine source VM state", err)
	}
	if active {
		return &ce.CustomError{Title: "Source VM did not shut down", Message: "Migration aborted; the source domain remains defined"}
	}

	for i := range disks {
		if err := createAndCopyMigrationDisk(sourceConn, destConn, &disks[i]); err != nil {
			if disks[i].destVol != nil {
				createdDest = append(createdDest, disks[i].destVol)
			}
			return fail("Unable to copy disk "+disks[i].sourcePath, err)
		}
		createdDest = append(createdDest, disks[i].destVol)
	}

	// Rewrite only exact disk paths and the root domain name.
	destinationXML := domainXML
	for oldPath, newPath := range pathMap {
		destinationXML = rewriteMigrationXMLPath(destinationXML, oldPath, newPath)
	}
	destinationXML = strings.Replace(destinationXML, "<name>"+xmlEscape(sourceVM)+"</name>", "<name>"+xmlEscape(destinationVM)+"</name>", 1)

	destDomain, err := destConn.DomainDefineXML(destinationXML)
	if err != nil {
		return fail("Unable to define destination VM", err)
	}
	defer destDomain.Free()

	orderedSnapshots, err := orderMigrationSnapshots(snapshots)
	if err != nil {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		return fail("Invalid source snapshot hierarchy", err)
	}
	for _, snap := range orderedSnapshots {
		snapshotXML := rewriteSnapshotDomainName(snap.xml, sourceVM, destinationVM)
		for oldPath, newPath := range pathMap {
			snapshotXML = rewriteMigrationXMLPath(snapshotXML, oldPath, newPath)
		}
		flags := libvirt.DOMAIN_SNAPSHOT_CREATE_REDEFINE
		created, e := destDomain.CreateSnapshotXML(snapshotXML, flags)
		if e != nil {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return fail("Unable to restore snapshot metadata "+snap.name, e)
		}
		_ = created.Free()
	}
	for _, snap := range orderedSnapshots {
		if !snap.current {
			continue
		}
		snapshotXML := rewriteSnapshotDomainName(snap.xml, sourceVM, destinationVM)
		for oldPath, newPath := range pathMap {
			snapshotXML = rewriteMigrationXMLPath(snapshotXML, oldPath, newPath)
		}
		created, e := destDomain.CreateSnapshotXML(snapshotXML, libvirt.DOMAIN_SNAPSHOT_CREATE_REDEFINE|libvirt.DOMAIN_SNAPSHOT_CREATE_CURRENT)
		if e != nil {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return fail("Unable to designate current destination snapshot "+snap.name, e)
		}
		_ = created.Free()
	}

	// Confirm the destination definition and snapshot inventory before
	// removing the source definition or its storage.
	destSnapshots, err := destDomain.ListAllSnapshots(0)
	if err != nil {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		return fail("Unable to verify destination snapshots", err)
	}
	destinationSnapshotNames := make(map[string]bool, len(destSnapshots))
	destinationCurrent := ""
	for _, snap := range destSnapshots {
		name, nameErr := snap.GetName()
		current, currentErr := snap.IsCurrent(0)
		_ = snap.Free()
		if nameErr != nil || currentErr != nil {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			if nameErr != nil {
				return fail("Unable to verify destination snapshot name", nameErr)
			}
			return fail("Unable to verify destination current snapshot", currentErr)
		}
		destinationSnapshotNames[name] = true
		if current {
			destinationCurrent = name
		}
	}
	if len(destinationSnapshotNames) != len(snapshots) {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		return &ce.CustomError{Title: "Destination snapshot verification failed", Message: fmt.Sprintf("expected %d snapshots, found %d", len(snapshots), len(destinationSnapshotNames))}
	}
	for _, snap := range snapshots {
		if !destinationSnapshotNames[snap.name] {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return &ce.CustomError{Title: "Destination snapshot verification failed", Message: "snapshot " + snap.name + " is missing"}
		}
		if snap.current && destinationCurrent != snap.name {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return &ce.CustomError{Title: "Destination current snapshot verification failed", Message: fmt.Sprintf("expected %q, found %q", snap.name, destinationCurrent)}
		}
	}
	if destinationCurrent != "" {
		foundCurrent := false
		for _, snap := range snapshots {
			if snap.current && snap.name == destinationCurrent {
				foundCurrent = true
				break
			}
		}
		if !foundCurrent {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return &ce.CustomError{Title: "Destination current snapshot verification failed", Message: "unexpected current snapshot " + destinationCurrent}
		}
	}

	if err := srcDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA); err != nil {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		return fail("Destination created, but source VM could not be undefined", err)
	}
	migrationCommitted = true

	// Storage cleanup is deliberately last. A cleanup failure leaves the
	// destination usable and is reported without rolling it back.
	var cleanupErrors []string
	for i := range disks {
		if disks[i].sourceVol != nil {
			if e := disks[i].sourceVol.Delete(0); e != nil {
				cleanupErrors = append(cleanupErrors, disks[i].sourcePath+": "+e.Error())
			}
		}
		if disks[i].destVol != nil {
			_ = disks[i].destVol.Free()
			disks[i].destVol = nil
		}
	}
	if len(cleanupErrors) > 0 {
		return &ce.CustomError{Title: "Migration completed, but source storage cleanup was incomplete", Message: strings.Join(cleanupErrors, "\n")}
	}

	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign("VM " + hftx.Brown(sourceVM) + " migrated to " + hftx.Brown(destinationVM) + " on " + hftx.Brown(destinationConnection)))
	}
	return nil
}

func prepareMigrationDisks(sourceConn, destConn *libvirt.Connect, domain migrationDomainXML, sourceVM, destinationVM, requestedPool string, hasSnapshots bool) ([]migrationDisk, map[string]string, error) {
	var disks []migrationDisk
	completed := false
	defer func() {
		if !completed {
			for i := range disks {
				if disks[i].sourceVol != nil {
					_ = disks[i].sourceVol.Free()
				}
			}
		}
	}()
	pathMap := make(map[string]string)
	destinationNames := make(map[string]bool)
	poolRequired := make(map[string]uint64)
	for _, disk := range domain.Devices.Disks {
		if disk.Device == "cdrom" || disk.Device == "floppy" {
			continue
		}
		if disk.Type != "file" || disk.Source.File == "" {
			return nil, nil, fmt.Errorf("disk %q is not a file-backed volume; only file-backed qcow2/raw volumes are supported", disk.Source.File)
		}
		if disk.BackingStore != nil {
			backing := disk.BackingStore
			if backing.Source.File != "" || backing.Source.Dev != "" || backing.BackingStore != nil {
				return nil, nil, fmt.Errorf("disk %q has an external backing chain; vmman supports internal snapshots only", disk.Source.File)
			}
		}
		sourceVol, err := sourceConn.LookupStorageVolByPath(disk.Source.File)
		if err != nil {
			return nil, nil, fmt.Errorf("cannot resolve source volume %q: %w", disk.Source.File, err)
		}
		info, err := sourceVol.GetInfo()
		if err != nil {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("cannot inspect source volume %q: %w", disk.Source.File, err)
		}
		if info.Capacity == 0 {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("source volume %q reports zero capacity", disk.Source.File)
		}
		sourcePool, err := sourceVol.LookupPoolByVolume()
		if err != nil {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("cannot determine source pool for %q: %w", disk.Source.File, err)
		}
		poolName, err := sourcePool.GetName()
		_ = sourcePool.Free()
		if err != nil {
			_ = sourceVol.Free()
			return nil, nil, err
		}
		targetPool := requestedPool
		if targetPool == "" {
			targetPool = poolName
		}
		pool, err := destConn.LookupStoragePoolByName(targetPool)
		if err != nil {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("destination pool %q does not exist: %w", targetPool, err)
		}
		poolInfo, err := pool.GetInfo()
		if err != nil {
			_ = pool.Free()
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("cannot inspect destination pool %q: %w", targetPool, err)
		}
		if poolInfo.State != libvirt.STORAGE_POOL_RUNNING {
			_ = pool.Free()
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("destination pool %q is not active", targetPool)
		}
		poolXML, err := pool.GetXMLDesc(0)
		_ = pool.Free()
		if err != nil {
			_ = sourceVol.Free()
			return nil, nil, err
		}
		var poolType struct {
			Type string `xml:"type,attr"`
		}
		if err := xml.Unmarshal([]byte(poolXML), &poolType); err != nil || poolType.Type != "dir" {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("destination pool %q must be a directory-backed pool", targetPool)
		}
		volName := filepath.Base(disk.Source.File)
		volName = renameMigrationVolume(volName, sourceVM, destinationVM)
		destinationKey := targetPool + "\x00" + volName
		if destinationNames[destinationKey] {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("multiple source disks map to destination volume %q in pool %q", volName, targetPool)
		}
		if _, err := poolVolumeByName(destConn, targetPool, volName); err == nil {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("destination volume %q already exists in pool %q", volName, targetPool)
		}
		format := disk.Driver.Type
		if format == "" {
			format = "qcow2"
		}
		if format != "qcow2" && format != "raw" {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("unsupported disk format %q for %q", format, disk.Source.File)
		}
		if hasSnapshots && format != "qcow2" {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("disk %q uses %s but the VM has internal snapshots; snapshot-bearing disks must be qcow2", disk.Source.File, format)
		}
		destPool, err := destConn.LookupStoragePoolByName(targetPool)
		if err != nil {
			_ = sourceVol.Free()
			return nil, nil, err
		}
		poolPath := shared.PoolTargetPath(destPool)
		_ = destPool.Free()
		if poolPath == "" {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("destination pool %q has no filesystem target path", targetPool)
		}
		destPath := filepath.Join(poolPath, volName)
		if _, exists := pathMap[disk.Source.File]; exists {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("source volume %q is attached more than once", disk.Source.File)
		}
		allocation := info.Allocation
		if allocation == 0 {
			allocation = info.Capacity
		}
		poolRequired[targetPool] += allocation
		if poolInfo.Available < poolRequired[targetPool] {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("destination pool %q has insufficient free space: need approximately %d bytes of allocated storage, have %d", targetPool, poolRequired[targetPool], poolInfo.Available)
		}
		destinationNames[destinationKey] = true
		pathMap[disk.Source.File] = destPath
		disks = append(disks, migrationDisk{
			sourcePath: disk.Source.File, poolName: targetPool,
			volumeName: volName, format: format, capacity: info.Capacity, sourceVol: sourceVol,
		})
	}
	if len(disks) == 0 {
		return nil, nil, errors.New("source VM has no migratable file-backed disks")
	}
	completed = true
	return disks, pathMap, nil
}

func sameHypervisorURI(sourceURI, destinationURI string) bool {
	source, err1 := url.Parse(sourceURI)
	destination, err2 := url.Parse(destinationURI)
	if err1 != nil || err2 != nil {
		return sourceURI == destinationURI
	}
	sourceHost := strings.ToLower(source.Hostname())
	destinationHost := strings.ToLower(destination.Hostname())
	if (sourceHost == "" && (destinationHost == "localhost" || destinationHost == "127.0.0.1")) ||
		(destinationHost == "" && (sourceHost == "localhost" || sourceHost == "127.0.0.1")) {
		return true
	}
	return sourceHost == destinationHost
}

func poolVolumeByName(conn *libvirt.Connect, poolName, volumeName string) (*libvirt.StorageVol, error) {
	pool, err := conn.LookupStoragePoolByName(poolName)
	if err != nil {
		return nil, err
	}
	defer pool.Free()
	vol, err := pool.LookupStorageVolByName(volumeName)
	if err == nil {
		_ = vol.Free()
	}
	return vol, err
}

func renameMigrationVolume(name, sourceVM, destinationVM string) string {
	if sourceVM == destinationVM {
		return name
	}
	if name == sourceVM {
		return destinationVM
	}
	for _, separator := range []string{"_", "-", "."} {
		prefix := sourceVM + separator
		if strings.HasPrefix(name, prefix) {
			return destinationVM + name[len(sourceVM):]
		}
	}
	return name
}

func createAndCopyMigrationDisk(sourceConn, destConn *libvirt.Connect, disk *migrationDisk) error {
	volXML := fmt.Sprintf(`<volume><name>%s</name><capacity unit="bytes">%d</capacity><target><format type="%s"/></target></volume>`,
		xmlEscape(disk.volumeName), disk.capacity, disk.format)
	pool, err := destConn.LookupStoragePoolByName(disk.poolName)
	if err != nil {
		return err
	}
	destVol, err := pool.StorageVolCreateXML(volXML, 0)
	_ = pool.Free()
	if err != nil {
		return fmt.Errorf("cannot create destination volume %q: %w", disk.volumeName, err)
	}
	disk.destVol = destVol

	srcStream, err := sourceConn.NewStream(0)
	if err != nil {
		return err
	}
	defer srcStream.Free()
	dstStream, err := destConn.NewStream(0)
	if err != nil {
		return err
	}
	defer dstStream.Free()

	if err := destVol.Upload(dstStream, 0, 0, libvirt.STORAGE_VOL_UPLOAD_SPARSE_STREAM); err != nil {
		return fmt.Errorf("cannot initialize destination upload stream: %w", err)
	}
	if err := disk.sourceVol.Download(srcStream, 0, 0, libvirt.STORAGE_VOL_DOWNLOAD_SPARSE_STREAM); err != nil {
		_ = dstStream.Abort()
		return fmt.Errorf("cannot initialize source download stream: %w", err)
	}

	sendErr := srcStream.SparseRecvAll(
		func(_ *libvirt.Stream, data []byte) (int, error) {
			total := 0
			for total < len(data) {
				n, e := dstStream.Send(data[total:])
				total += n
				if e != nil {
					return total, e
				}
				if n == 0 {
					return total, errors.New("destination stream accepted zero bytes")
				}
			}
			return total, nil
		},
		func(_ *libvirt.Stream, holeLength int64) error {
			return dstStream.SendHole(holeLength, 0)
		},
	)
	if sendErr != nil {
		_ = srcStream.Abort()
		_ = dstStream.Abort()
		return fmt.Errorf("disk stream transfer failed: %w", sendErr)
	}
	if err := srcStream.Finish(); err != nil {
		_ = dstStream.Abort()
		return fmt.Errorf("source stream did not finish cleanly: %w", err)
	}
	if err := dstStream.Finish(); err != nil {
		return fmt.Errorf("destination stream did not finish cleanly: %w", err)
	}
	destinationInfo, err := disk.destVol.GetInfo()
	if err != nil {
		return fmt.Errorf("unable to verify destination volume %q: %w", disk.volumeName, err)
	}
	if destinationInfo.Capacity != disk.capacity {
		return fmt.Errorf("destination volume %q has capacity %d bytes; expected %d", disk.volumeName, destinationInfo.Capacity, disk.capacity)
	}
	return nil
}

func exportMigrationSnapshots(domain *libvirt.Domain) ([]migrationSnapshot, error) {
	snaps, err := domain.ListAllSnapshots(0)
	if err != nil {
		return nil, err
	}
	defer func() {
		for _, snap := range snaps {
			_ = snap.Free()
		}
	}()
	result := make([]migrationSnapshot, 0, len(snaps))
	currentCount := 0
	seen := make(map[string]bool)
	for _, snap := range snaps {
		name, err := snap.GetName()
		if err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate snapshot name %q", name)
		}
		seen[name] = true
		data, err := snap.GetXMLDesc(0)
		if err != nil {
			return nil, err
		}
		var meta migrationSnapshotXML
		if err := xml.Unmarshal([]byte(data), &meta); err != nil {
			return nil, err
		}
		current, err := snap.IsCurrent(0)
		if err != nil {
			return nil, err
		}
		if current {
			currentCount++
		}
		result = append(result, migrationSnapshot{name: name, parent: meta.Parent.Name, xml: data, current: current})
	}
	if currentCount > 1 {
		return nil, errors.New("more than one snapshot is marked current")
	}
	return result, nil
}

func orderMigrationSnapshots(snapshots []migrationSnapshot) ([]migrationSnapshot, error) {
	byName := make(map[string]migrationSnapshot, len(snapshots))
	for _, snap := range snapshots {
		byName[snap.name] = snap
	}
	for _, snap := range snapshots {
		if snap.parent != "" {
			if _, ok := byName[snap.parent]; !ok {
				return nil, fmt.Errorf("snapshot %q references missing parent %q", snap.name, snap.parent)
			}
		}
	}
	ordered := make([]migrationSnapshot, 0, len(snapshots))
	added := make(map[string]bool)
	for len(ordered) < len(snapshots) {
		progress := false
		for _, snap := range snapshots {
			if added[snap.name] || (snap.parent != "" && !added[snap.parent]) {
				continue
			}
			ordered = append(ordered, snap)
			added[snap.name] = true
			progress = true
		}
		if !progress {
			return nil, errors.New("snapshot hierarchy contains a cycle")
		}
	}
	return ordered, nil
}

func rewriteMigrationXMLPath(document, oldPath, newPath string) string {
	oldEscaped := xmlEscape(oldPath)
	newEscaped := xmlEscape(newPath)
	document = strings.ReplaceAll(document, `file="`+oldEscaped+`"`, `file="`+newEscaped+`"`)
	document = strings.ReplaceAll(document, `dev="`+oldEscaped+`"`, `dev="`+newEscaped+`"`)
	document = strings.ReplaceAll(document, `>`+oldEscaped+`<`, `>`+newEscaped+`<`)
	return document
}

func rewriteSnapshotDomainName(document, sourceVM, destinationVM string) string {
	start := strings.Index(document, "<domain")
	if start < 0 {
		return document
	}
	endOffset := strings.Index(document[start:], "</domain>")
	if endOffset < 0 {
		return document
	}
	end := start + endOffset + len("</domain>")
	domainXML := document[start:end]
	domainXML = strings.Replace(domainXML, "<name>"+xmlEscape(sourceVM)+"</name>", "<name>"+xmlEscape(destinationVM)+"</name>", 1)
	return document[:start] + domainXML + document[end:]
}

func xmlEscape(value string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
	return r.Replace(value)
}
