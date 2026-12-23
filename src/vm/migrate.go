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
	"vmman4/snapshot"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"
)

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
	migrationProgress("[1/8] Preflight: resolving source/destination and validating VM configuration...")
	if destinationConnection == "" || sourceVM == "" || destinationVM == "" {
		return &ce.CustomError{Title: "Invalid migration arguments"}
	}

	migrationProgress("  Resolving source hypervisor connection...")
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

	migrationProgress("  Connecting to source and destination hypervisors...")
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

	// Preflight: export the same inactive, secure, migratable XML used by
	// vm dumpxml, but retain it in memory for the destination definition.
	migrationProgress("  Exporting inactive, secure, migratable source VM XML...")
	domainXML, err := GetMigratableDomainXML(srcDomain)
	if err != nil {
		return fail("Unable to read inactive source domain XML", err)
	}
	migrationProgress("  Source VM XML exported; validating destination compatibility...")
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
	migrationProgress("  Checking destination libvirt networks...")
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

	// Preflight: export snapshot XML through the same snapshot-package
	// helper used by snapshot dumpxml -t.
	migrationProgress("  Exporting source snapshot XML and hierarchy...")
	snapshots, err := snapshot.ExportSnapshotDefinitions(srcDomain)
	if err != nil {
		return fail("Unable to export source snapshot metadata", err)
	}
	orderedSnapshots, err := snapshot.OrderSnapshotDefinitions(snapshots)
	if err != nil {
		return fail("Invalid source snapshot hierarchy", err)
	}
	migrationProgress("  Exported VM XML and %d snapshot XML definition(s).", len(snapshots))

	migrationProgress("  Checking destination storage pools, disk formats, volume names and free space...")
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

	migrationProgress("[1/8] Preflight passed: %d disk(s) validated; destination pools, volumes, VM name, UUID and networks checked.", len(disks))

	// Stage 2: all static preflight checks have passed. Stop the source before reading
	// any disk bytes.
	migrationProgress("[2/8] Shutting down source VM %q...", sourceVM)
	shared.Wait4Shutdown(srcDomain, sourceVM)
	active, err := srcDomain.IsActive()
	if err != nil {
		return fail("Unable to determine source VM state", err)
	}
	if active {
		return &ce.CustomError{Title: "Source VM did not shut down", Message: "Migration aborted; the source domain remains defined"}
	}
	migrationProgress("  Source VM is shut off; disk images are ready for a consistent copy.")

	// Stage 3: copy each volume byte-for-byte using sparse libvirt streams.
	migrationProgress("[3/8] Copying %d disk image(s) to the destination...", len(disks))
	for i := range disks {
		migrationProgress("  Disk %d/%d: %s -> pool %s / volume %s (%d bytes)",
			i+1, len(disks), disks[i].sourcePath, disks[i].poolName, disks[i].volumeName, disks[i].capacity)
		if err := createAndCopyMigrationDisk(sourceConn, destConn, &disks[i]); err != nil {
			if disks[i].destVol != nil {
				createdDest = append(createdDest, disks[i].destVol)
			}
			return fail("Unable to copy disk "+disks[i].sourcePath, err)
		}
		createdDest = append(createdDest, disks[i].destVol)
		migrationProgress("  Disk %d/%d copied and verified.", i+1, len(disks))
	}

	// Stage 4: rewrite only exact disk paths and the root domain name.
	destinationXML := domainXML
	for oldPath, newPath := range pathMap {
		destinationXML = rewriteMigrationXMLPath(destinationXML, oldPath, newPath)
	}
	destinationXML = strings.Replace(destinationXML, "<name>"+xmlEscape(sourceVM)+"</name>", "<name>"+xmlEscape(destinationVM)+"</name>", 1)
	if err := verifyMigrationDiskPaths(destinationXML, pathMap); err != nil {
		return fail("Destination VM XML disk path rewrite failed", err)
	}

	migrationProgress("[4/8] Defining destination VM %q...", destinationVM)
	destDomain, err := destConn.DomainDefineXML(destinationXML)
	if err != nil {
		return fail("Unable to define destination VM", err)
	}
	defer destDomain.Free()

	// Stage 5: restore snapshot metadata parent-first. The qcow2 images
	// already contain the actual internal disk snapshots.
	migrationProgress("[5/8] Recreating %d internal snapshot definition(s)...", len(orderedSnapshots))
	for i, snap := range orderedSnapshots {
		snapshotXML := rewriteSnapshotDomainName(snap.XML, sourceVM, destinationVM)
		for oldPath, newPath := range pathMap {
			snapshotXML = rewriteMigrationXMLPath(snapshotXML, oldPath, newPath)
		}
		if _, e := snapshot.RedefineSnapshotXML(destDomain, snapshotXML, false); e != nil {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return fail("Unable to restore snapshot metadata "+snap.Name, e)
		}
		migrationProgress("  Snapshot %d/%d restored: %s", i+1, len(orderedSnapshots), snap.Name)
	}
	for _, snap := range orderedSnapshots {
		if !snap.Current {
			continue
		}
		snapshotXML := rewriteSnapshotDomainName(snap.XML, sourceVM, destinationVM)
		for oldPath, newPath := range pathMap {
			snapshotXML = rewriteMigrationXMLPath(snapshotXML, oldPath, newPath)
		}
		if _, e := snapshot.RedefineSnapshotXML(destDomain, snapshotXML, true); e != nil {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return fail("Unable to designate current destination snapshot "+snap.Name, e)
		}
		migrationProgress("  Current snapshot designation restored: %s", snap.Name)
	}

	// Stage 6: confirm the destination definition and snapshot inventory
	// before removing the source definition or its storage.
	migrationProgress("[6/8] Verifying destination VM definition and snapshot inventory...")
	definedName, err := destDomain.GetName()
	if err != nil {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		return fail("Unable to verify destination VM definition", err)
	}
	if definedName != destinationVM {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		return &ce.CustomError{Title: "Destination VM verification failed", Message: fmt.Sprintf("expected name %q, found %q", destinationVM, definedName)}
	}
	destUUID, err := destDomain.GetUUIDString()
	if err != nil || destUUID != sourceUUID {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		if err != nil {
			return fail("Unable to verify destination VM UUID", err)
		}
		return &ce.CustomError{Title: "Destination VM UUID verification failed", Message: fmt.Sprintf("expected %q, found %q", sourceUUID, destUUID)}
	}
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
		if !destinationSnapshotNames[snap.Name] {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return &ce.CustomError{Title: "Destination snapshot verification failed", Message: "snapshot " + snap.Name + " is missing"}
		}
		if snap.Current && destinationCurrent != snap.Name {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return &ce.CustomError{Title: "Destination current snapshot verification failed", Message: fmt.Sprintf("expected %q, found %q", snap.Name, destinationCurrent)}
		}
	}
	if destinationCurrent != "" {
		foundCurrent := false
		for _, snap := range snapshots {
			if snap.Current && snap.Name == destinationCurrent {
				foundCurrent = true
				break
			}
		}
		if !foundCurrent {
			_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
			return &ce.CustomError{Title: "Destination current snapshot verification failed", Message: "unexpected current snapshot " + destinationCurrent}
		}
	}

	migrationProgress("  Destination verification passed: %d snapshot(s); current=%q.", len(destinationSnapshotNames), destinationCurrent)

	// The destination is now fully created and verified. With -k, this is
	// the commit point: retain both copies and bypass the deferred rollback,
	// which would otherwise delete the destination volumes on return.
	if KeepSourceVM {
		migrationCommitted = true
		for i := range disks {
			if disks[i].destVol != nil {
				_ = disks[i].destVol.Free()
				disks[i].destVol = nil
			}
		}
		if !shared.QuietOutput {
			fmt.Println(hftx.TipSign("The -k (--keepsource) flag was set: source VM and storage were retained; destination VM and storage were also retained."))
		}
		return nil
	}

	// Stage 7: remove the source definition only after destination verification.
	migrationProgress("[7/8] Removing the source VM definition...")
	if err := srcDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA); err != nil {
		_ = destDomain.UndefineFlags(libvirt.DOMAIN_UNDEFINE_SNAPSHOTS_METADATA)
		return fail("Destination created, but source VM could not be undefined", err)
	}
	migrationCommitted = true

	// Stage 8: storage cleanup is deliberately last. A cleanup failure
	// leaves the destination usable and is reported without rolling it back.
	migrationProgress("[8/8] Removing source disk volumes...")
	var cleanupErrors []string
	for i := range disks {
		if disks[i].sourceVol != nil {
			migrationProgress("  Removing source volume %d/%d: %s", i+1, len(disks), disks[i].sourcePath)
			if e := disks[i].sourceVol.Delete(0); e != nil {
				cleanupErrors = append(cleanupErrors, disks[i].sourcePath+": "+e.Error())
			} else {
				migrationProgress("  Source volume removed: %s", disks[i].sourcePath)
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
		poolType := shared.PoolType(pool)
		_ = pool.Free()
		if poolType == "" {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("cannot determine the backend type of destination pool %q", targetPool)
		}
		if poolType != "dir" {
			_ = sourceVol.Free()
			return nil, nil, fmt.Errorf("destination pool %q must be a directory-backed pool (found %q)", targetPool, poolType)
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
	migrationProgress("    Creating destination volume %q in pool %q...", disk.volumeName, disk.poolName)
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

	migrationProgress("    Starting sparse volume transfer...")
	if err := destVol.Upload(dstStream, 0, 0, libvirt.STORAGE_VOL_UPLOAD_SPARSE_STREAM); err != nil {
		return fmt.Errorf("cannot initialize destination upload stream: %w", err)
	}
	if err := disk.sourceVol.Download(srcStream, 0, 0, libvirt.STORAGE_VOL_DOWNLOAD_SPARSE_STREAM); err != nil {
		_ = dstStream.Abort()
		return fmt.Errorf("cannot initialize source download stream: %w", err)
	}

	var transferred int64
	lastReportedPercent := -1
	reportTransfer := func(amount int64) {
		transferred += amount
		if shared.QuietOutput || disk.capacity == 0 {
			return
		}
		percent := int(float64(transferred) * 100 / float64(disk.capacity))
		if percent > 100 {
			percent = 100
		}
		if percent > lastReportedPercent && percent < 100 && percent >= lastReportedPercent+10 {
			fmt.Printf("\r        Transfer progress: %3d%%", percent)
			lastReportedPercent = percent
		}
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
			reportTransfer(int64(total))
			return total, nil
		},
		func(_ *libvirt.Stream, holeLength int64) error {
			if err := dstStream.SendHole(holeLength, 0); err != nil {
				return err
			}
			reportTransfer(holeLength)
			return nil
		},
	)
	if !shared.QuietOutput && lastReportedPercent >= 0 {
		fmt.Println()
	}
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
	if !shared.QuietOutput {
		fmt.Printf("\r        Transfer progress: 100%%\n")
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

func rewriteMigrationXMLPath(document, oldPath, newPath string) string {
	oldEscaped := xmlEscape(oldPath)
	newEscaped := xmlEscape(newPath)
	// libvirt emits single-quoted attributes; accept both quoting styles
	for _, attr := range []string{"file", "dev"} {
		for _, q := range []string{`'`, `"`} {
			document = strings.ReplaceAll(document, attr+`=`+q+oldEscaped+q, attr+`=`+q+newEscaped+q)
		}
	}
	document = strings.ReplaceAll(document, `>`+oldEscaped+`<`, `>`+newEscaped+`<`)
	return document
}

// verifyMigrationDiskPaths : ensures every rewritten disk in the destination
// XML points to its new path, so a failed rewrite can never silently leave
// the destination VM referencing the source disk paths.
func verifyMigrationDiskPaths(document string, pathMap map[string]string) error {
	var parsed migrationDomainXML
	if err := xml.Unmarshal([]byte(document), &parsed); err != nil {
		return fmt.Errorf("cannot parse rewritten domain XML: %w", err)
	}
	for _, disk := range parsed.Devices.Disks {
		if newPath, ok := pathMap[disk.Source.File]; ok && newPath != disk.Source.File {
			return fmt.Errorf("disk source %q was not rewritten to %q", disk.Source.File, newPath)
		}
	}
	return nil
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
