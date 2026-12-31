# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## Unreleased 

## 1.10.0 - 2026.12.30

### Added

- Dynamic shell completion (bash/zsh): TAB now completes VM, pool, volume and snapshot names from the hypervisor selected by `-c`/`-C`, as well as saved connections and clusters. Only the relevant objects are offered (e.g. `vm start` only offers shut off VMs, `vm unpause` only paused ones), the snapshots offered are those of the VM typed before them, and the volumes those of the pool typed before them. Completion never prompts for SSH credentials, and gives up after 5 seconds on an unreachable hypervisor

### Changed

- **Potentially breaking:** positional arguments now follow a consistent order: other arguments first, the command's target (VM, pool, volume, cluster, snapshot) last. Scripts using the old order must be updated:
  - `vm setvmem MIN [MAX] VM` (was `VM MIN [MAX]`)
  - `vm setvcpus COUNT VM` (was `VM COUNT`)
  - `vm dumpxml FILE VM` (was `VM FILE`)
  - `vm provision IP TEMPLATE HOST` (was `HOST IP TEMPLATE`)
  - `vm migrate [-p DEST_POOL] DEST_CONNECTION SRC_VM [DEST_VM]` (was `DEST_CONNECTION SRC_VM [DEST_POOL|-] [DEST_VM]`): the destination pool is now the `-p`/`--pool` flag, and the `-` placeholder is gone
  - `pool create PATH NAME` (was `NAME PATH`)
  - `pool dumpxml FILE NAME` (was `NAME FILE`)
  - `vol create SIZE_GB POOL NAME` (was `POOL NAME SIZE_GB`)

### Fixed

- `snap create`, `snap revert` and `snap rm` no longer crash when given too few arguments; snapshot subcommands now show their arguments in `--help`

## 1.9.1 - 2026.12.22

### Fixed

- Fixed issue where `vmman vm migrate [-k] DEST_CONNECTION SOURCE_VM DEST_POOL DEST_VM` to migrate/copy a VM under a new name would copy the storage back-end but the new VM would still retain the old storage back-end name in its definition

## 1.9.0 - 2026.12.22

### Added

- `vm importxml FILE` : defines (or redefines) a VM from an XML file, such as one produced by `vm dumpxml`
- `pool importxml FILE` : defines (or redefines) a storage pool from an XML file, such as one produced by `pool dumpxml`


## 1.8.0 - 2026.12.22

### Added

- added 2 new commands, `pool xmldump` and `pool info`
## 1.7.1 - 2026.12.20

### Fixed

- Major bug where `cluster snaprev` executed a snapshot __removal__ instead of a revert


## 1.7.0 - 2026.12.17

### Added

- `vm pause VM1 [VM2..VMn]` / `vm unpause VM1 [VM2..VMn]` : VMs can now be paused. CPU usage is frozen, but the memory stays allocated; a paused VM has to be unpaused before being stopped


## 1.6.3 - 2026.12.17

### Changed

- Prettified the output : made it easier to read in many situations; trivial changes, no real functional changes there
- `vmman env create` will not allow to name a connection file `env.json` or `clusters.json` anymore as those are reserved filenames

## 1.6.2 - 2026.12.07

### Added

- `-k | --keepsource` flag so we can preserve the source VM. This, somehow it had been overlooked.


## 1.6.1 - 2026.12.07

### Added

- Enhanced output during migrations so that the user is not left in the dark while the migration runs. Usefull as this is a lengthy process

### Changed

- Refactored some code so that MigrateVM() re-uses some of the code now


## 1.6.0 - 2026.12.07

### Added

- `vm migrate` : performs an offline VM migration


## 1.5.1 - 2026.12.03

### Changed

- `snap importxml` now uses the proper snapshot creation flag, `libvirt.DOMAIN_SNAPSHOT_CREATE_REDEFINE` 

## 1.5.0 - 2026.12.03

### Added

- New `-t | --tree` flag to `snap dumpxml` that allows a full snapshot tree to be xml-dumped
- New command: `importxml VM XMLFILE` to import an xml file as a snapshot tree

## 1.4.3 - 2026.11.27

### Changed

- Enhanced coloured output in various commands (cosmetic changes only)


## 1.4.2 - 2026.11.27

### Removed

- db support mentions in src/cmd/root.go. Mainly cosmetic, but it showed up in `vmman -h`, which might be confusing if one did not know I intended not to mention db support anymore

## 1.4.1 - 2026.11.27

### Changed

- Network management in guest domains is now consistent across all distros (`vmman vm provision`)

## 1.4.0 - 2026-11-23

### Added

- In-cluster snapshot removal with _cluster snaprm [snapshot_name] cluster_name_
- In-cluster snapshot creation with _cluster snapset snapshot_name [parent_snapshot_name] cluster_name_

### Removed

- Database support, which hasn't yet made it yet in the final release

### Changed
- More consistent coloured output in various the snapshot commands


## 1.3.0 - 2026-11-22

### Added

- Shortened command aliases
- `-k` (`--kill`) switch to the VM shutdown commands

## 1.2.5 - 2026-11-17

### Changed

- Another round of TUI standardizations
- Refactored the `snapshot` package
- Refactored `vm setvmem`

## 1.2.4 - 2026-11-17

### Changed

- TUI enhancements
- Refactored (renamed) files across packages

## 1.2.3 - 2026-11-17

### Removed

- Short flag `-d`, as it conflicted with other flags; `--db` is kept

## 1.2.2 - 2026-11-17

### Changed

- Minor TUI enhancements and fixes

### Removed

- Support for archlinux, macOS and Windows

## 1.2.1 - 2026-09-17

### Changed

- Parameter ordering in the `cluster` command

## 1.2.0 - 2026-09-17

### Changed

- Stop/Start VM(s) now pause 3 seconds between operations

## 1.1.0 - 2026-09-14

### Added

- New `cluster` command group: `ls`, `define`, `remove`, `start`, `stop`, `reset`
- `cluster CLUSTER_NAME snaprev [SNAPSHOT_NAME]` to revert every node in a cluster to a snapshot
- `vol attach VM POOL NAME` command: attaches an existing volume to a VM as a new virtio disk, shutting the VM down first if it is running
- Missing `--help`/`Example` text across `src/cmd/` (notably the `vm` and `conn` command groups, which had none)

### Fixed

- Stale/copy-pasted flag and command descriptions in the `conn` group

## 1.0.0 - 2026-09-14

First stable release.

### Added

- New `vol`/`volume` command group: `create`, `rm`, `list`/`ls`
- `pool` command group extended with `create`, `start`, `stop`, `rm` (previously `list` only)

### Changed

- Installed binary renamed from `vmman4` to `vmman` (the package name stays `vmman4` on every format)

## 0.30.0 - 2026-09-09

### Added

- Windows build support

### Changed

- Version numbering is now SemVer-aligned
- Go version bumped to 1.27.1