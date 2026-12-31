// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/cmd/vm_commands.go
// Original timestamp: 2026/05/26 21:21:12

package cmd

import (
	"fmt"

	"vmman4/vm"

	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"github.com/spf13/cobra"
)

// vmCmd covers all the vm-related subcommands
var vmCmd = &cobra.Command{
	Use:     "vm",
	Short:   "Virtual machines management",
	Long:    `Commands to manage the VMs`,
	Example: "vmman vm list",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println(hftx.ScrollSign("Available commands: vm [ list | info | stop[all] | start[all] | reset[all] | pause | unpause | remove | migrate ]"))
		fmt.Println(hftx.ScrollSign("other available commands: vm [console | rename setvmem | setvcpus | dumpxml | importxml | create | provision ]"))
	},
}

var vmLsCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Example: "vmman vm list",
	Short:   "List all VMs",
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.ListVMs(); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmInfoCmd = &cobra.Command{
	Use:     "info <VM>",
	Aliases: []string{"describe"},
	Example: "vmman vm info myvm",
	Short:   "Show detailed information about a VM",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.VmInfo(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmStartCmd = &cobra.Command{
	Use:     "start <VM...>",
	Aliases: []string{"up"},
	Example: "vmman vm start myvm\nvmman vm start myvm1 myvm2",
	Short:   "Start one or many VMs",
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.StartVM(args); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmStartAllCmd = &cobra.Command{
	Use:     "startall",
	Example: "vmman vm startall",
	Short:   "Start all VMs at once",
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.StartAll(); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmStopCmd = &cobra.Command{
	Use:     "stop <VM...>",
	Aliases: []string{"down", "shutdown"},
	Example: "vmman vm stop myvm\nvmman vm stop myvm1 myvm2",
	Short:   "Stop one or many VMs",
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.StopVM(args); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmStopAllCmd = &cobra.Command{
	Use:     "stopall",
	Aliases: []string{"shutdownall"},
	Example: "vmman vm stopall",
	Short:   "Stop all VMs at once",
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.StopAll(); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmResetCmd = &cobra.Command{
	Use:     "reset <VM...>",
	Aliases: []string{"restart", "reboot"},
	Example: "vmman vm reset myvm",
	Short:   "Stop then start one or many VMs",
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.ResetVM(args); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmResetAllCmd = &cobra.Command{
	Use:     "resetall",
	Aliases: []string{"restartall", "rebootall"},
	Example: "vmman vm resetall",
	Short:   "Stop/Start all VMs at once",
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.ResetAllVMs(); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmPauseCmd = &cobra.Command{
	Use:     "pause <VM...>",
	Aliases: []string{"suspend"},
	Example: "vmman vm pause myvm\nvmman vm pause myvm1 myvm2",
	Short:   "Pause one or many running VMs",
	Long:    `Freezes the VM's vCPUs. Its memory stays allocated on the hypervisor; use 'vm unpause' to resume it.`,
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.PauseVM(args); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmUnpauseCmd = &cobra.Command{
	Use:     "unpause <VM...>",
	Aliases: []string{"resume"},
	Example: "vmman vm unpause myvm\nvmman vm unpause myvm1 myvm2",
	Short:   "Unpause one or many paused VMs",
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.UnpauseVM(args); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmConsoleCmd = &cobra.Command{
	Use:     "console <VM>",
	Aliases: []string{"tty"},
	Example: "vmman vm console myvm\nvmman vm console myvm -f",
	Short:   "Open a console session on the VM",
	Long:    "The -f/--force flag disconnects a previous session on the same VM before opening the new one.",
	Args:    cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.Console(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmRenameCmd = &cobra.Command{
	Use:     "rename <OLD> <NEW>",
	Example: "vmman vm rename myvm newname",
	Short:   "Rename a VM",
	Long: `Be aware that that VM's underlying disk won't change name.
Also, if the VM holds any snapshot, they need to be removed before effecting the rename`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.RenameVM(args[0], args[1]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmSetMemCmd = &cobra.Command{
	Use:     "setvmem <MIN_MB> [MAX_MB] <VM>",
	Aliases: []string{"setmem"},
	Example: "vmman vm setvmem 2048 myvm\nvmman vm setvmem 2048 4096 myvm",
	Short:   "Set a VM's memory (in MiB)",
	Long: `Expects 1 or 2 numeric arguments before the VM name: min_mem [max_mem].
If only min_mem is passed, min_mem = max_mem.
Overcommitting the hypervisor's physical memory is warned about, but not blocked.`,
	Args: cobra.RangeArgs(2, 3),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.SetVMem(args[len(args)-1], args[:len(args)-1]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmSetVcpusCmd = &cobra.Command{
	Use:     "setvcpus <COUNT> <VM>",
	Aliases: []string{"setcpu", "setcpus"},
	Example: "vmman vm setvcpus 4 myvm",
	Short:   "Set a VM's vCPU count",
	Long:    `Overcommitting the hypervisor's physical CPUs is warned about, but not blocked.`,
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.SetVCPUs(args[1], args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmDumpXmlCmd = &cobra.Command{
	Use:     "dumpxml <FILE> <VM>",
	Aliases: []string{"dump", "xml"},
	Example: "vmman vm dumpxml myvm.xml myvm",
	Short:   "Dump a VM's XML configuration to a file",
	Long:    `Shuts the VM down (if active) before dumping its inactive, migratable XML description to FILE (.xml is appended if missing).`,
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.DumpVmXML(args[1], args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmImportXmlCmd = &cobra.Command{
	Use:     "importxml <FILE>",
	Aliases: []string{"applyxml"},
	Example: "vmman vm importxml myvm.xml",
	Short:   "Define (or redefine) a VM from an XML file",
	Long: `Defines the VM described by FILE (typically produced by 'vm dumpxml'); the VM is named after the XML's <name> and is not started.
If FILE does not exist and has no .xml extension, FILE.xml is tried.
If the VM already exists, its definition is updated (the UUIDs must match); on a running VM, the new definition takes effect on its next cold boot.
The disks referenced by the XML must already exist for the VM to start.`,
	Args: cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.ImportVmXML(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmCreateCmd = &cobra.Command{
	Use:     "create <spec.json>",
	Example: "vmman vm create myvm.json\nvmman vm create -s myvm-sample.json",
	Short:   "Create (define) a VM from a JSON spec file",
	Long: `Reads a VMSpec JSON file and defines the domain on the target hypervisor. The VM is not started; use 'vm start' to boot it.

Pass -s/--sample [outfile] instead of a real spec file to generate a fully annotated example spec (defaults to ~/.config/JFG/vmman4/vmspec.sample.json) -- useful if you're not familiar with libvirt's concepts (pools, volumes, networks, etc).`,
	Args: cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if vm.SampleMode {
			dest := vm.DefaultSampleFile()
			if len(args) == 1 {
				dest = args[0]
			}
			if err := vm.WriteSample(dest); err != nil {
				fmt.Println(err.Error())
			}
			return
		}
		if len(args) != 1 {
			fmt.Println("Usage: vm create <spec.json>  (or: vm create -s [outfile] to generate a sample)")
			return
		}
		if err := vm.CreateVM(args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmProvisionCmd = &cobra.Command{
	Use:     "provision <IP_ADDRESS> <TEMPLATE_NAME> <TARGET_HOSTNAME>",
	Example: "vmman vm provision 192.168.1.50 mytemplate newhost",
	Short:   "Clone a template VM into a new, network-provisioned VM",
	Long: `Clones TEMPLATE_NAME's disk (TEMPLATE_NAME.qcow2) and domain definition into a
new VM named TARGET_HOSTNAME, boots it, then uses the QEMU guest agent
(must already be installed and running in the template) to set its hostname
and network configuration and regenerate its SSH host keys.

Network defaults (storage pool, CIDR, gateway, DNS) come from an environment
JSON file -- see ~/.config/JFG/vmman4/env-sample.json for a baseline; pass
-E to use a file other than the default ~/.config/JFG/vmman4/env.json.`,
	Args: cobra.ExactArgs(3),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.ProvisionVM(args[2], args[0], args[1], vm.EnvFile); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmMigrateCmd = &cobra.Command{
	Use:     "migrate <DEST_CONNECTION> <SRC_VM> [DEST_VM]",
	Example: "vmman vm migrate oslo web01\nvmman vm migrate oslo web01 web01-new\nvmman vm migrate -p fastpool oslo web01 web01-new",
	Short:   "Move a VM to another hypervisor (offline)",
	Long: `Shuts down the source VM, copies its qcow2 disk images byte-for-byte,
defines the VM on the destination hypervisor, and recreates its internal
snapshot metadata. The source VM and disks are removed only after the
destination definition and snapshots have been verified.
If DEST_VM is omitted, the VM keeps its name. Use -p/--pool to pick the destination storage pool.`,
	Args: cobra.RangeArgs(2, 3),
	Run: func(cmd *cobra.Command, args []string) {
		destVM := ""
		if len(args) == 3 {
			destVM = args[2]
		}
		if err := vm.MigrateVM(args[0], args[1], vm.MigrateDestPool, destVM); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var vmRemoveCmd = &cobra.Command{
	Use:     "rm <VM...>",
	Aliases: []string{"remove", "destroy", "delete"},
	Example: "vmman vm rm myvm\nvmman vm rm myvm1 myvm2 -k",
	Short:   "Remove one or more VMs",
	Long:    `By default this command also removes the attached disks, unless the -k flag is passed`,
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := vm.RemoveVM(args); err != nil {
			fmt.Println(err.Error())
		}
	},
}

func init() {
	rootCmd.AddCommand(vmCmd, vmLsCmd, vmStartCmd, vmStopCmd)
	vmCmd.AddCommand(vmLsCmd, vmInfoCmd, vmCreateCmd, vmProvisionCmd, vmStartCmd, vmStartAllCmd, vmStopCmd, vmStopAllCmd, vmResetCmd,
		vmResetAllCmd, vmConsoleCmd,
		vmPauseCmd, vmUnpauseCmd, vmRenameCmd, vmRemoveCmd, vmSetMemCmd, vmSetVcpusCmd, vmDumpXmlCmd, vmImportXmlCmd, vmMigrateCmd)

	vmConsoleCmd.Flags().BoolVarP(&vm.ForceConsoleConnection, "force", "f", false, "Force previous session logout")
	vmRemoveCmd.Flags().BoolVarP(&vm.KeepStorage, "keep", "k", false, "Keep VM disk after removal")
	vmCreateCmd.Flags().BoolVarP(&vm.SampleMode, "sample", "s", false, "Write an annotated sample spec file instead of creating a VM")
	vmStopCmd.Flags().BoolVarP(&vm.KillVM, "kill", "k", false, "Kill the VM (ungracefull shutdown)")
	vmStopAllCmd.Flags().BoolVarP(&vm.KillVM, "kill", "k", false, "Kill the VM (ungracefull shutdown)")
	vmResetCmd.Flags().BoolVarP(&vm.KillVM, "kill", "k", false, "Kill the VM (ungracefull shutdown)")
	vmResetAllCmd.Flags().BoolVarP(&vm.KillVM, "kill", "k", false, "Kill the VM (ungracefull shutdown)")
	vmProvisionCmd.Flags().StringVarP(&vm.EnvFile, "environment", "E", "", "Environment file (default: ~/.config/JFG/vmman4/env.json)")
	vmMigrateCmd.Flags().BoolVarP(&vm.KeepSourceVM, "keepsource", "k", false, "Keep the migrated source VM on the hypervisor; do not erase")
	vmMigrateCmd.Flags().StringVarP(&vm.MigrateDestPool, "pool", "p", "", "Destination storage pool (default: same pool as the source disks)")

	// Shell completion: only the VMs a command can act on are offered (shut off ones for start...)
	vmInfoCmd.ValidArgsFunction = completeArgs(domainNames(nil))
	vmStartCmd.ValidArgsFunction = completeVariadic(domainNames(isInactive))
	vmStopCmd.ValidArgsFunction = completeVariadic(domainNames(isActive))
	vmResetCmd.ValidArgsFunction = completeVariadic(domainNames(isActive))
	vmPauseCmd.ValidArgsFunction = completeVariadic(domainNames(isRunning))
	vmUnpauseCmd.ValidArgsFunction = completeVariadic(domainNames(isPaused))
	vmConsoleCmd.ValidArgsFunction = completeArgs(domainNames(isActive))
	vmRenameCmd.ValidArgsFunction = completeArgs(domainNames(nil), noCompletion)
	vmSetMemCmd.ValidArgsFunction = completeTrailingTarget(1, domainNames(nil))
	vmSetVcpusCmd.ValidArgsFunction = completeArgs(noCompletion, domainNames(nil))
	vmDumpXmlCmd.ValidArgsFunction = completeArgs(fileCompletion, domainNames(nil))
	vmImportXmlCmd.ValidArgsFunction = completeArgs(fileCompletion)
	vmCreateCmd.ValidArgsFunction = completeArgs(fileCompletion)
	vmProvisionCmd.ValidArgsFunction = completeArgs(noCompletion, domainNames(nil), noCompletion)
	vmMigrateCmd.ValidArgsFunction = completeArgs(connectionNames, domainNames(nil), noCompletion)
	vmRemoveCmd.ValidArgsFunction = completeVariadic(domainNames(nil))
	for _, c := range []*cobra.Command{vmCmd, vmLsCmd, vmStartAllCmd, vmStopAllCmd, vmResetAllCmd} {
		c.ValidArgsFunction = noCompletion
	}
	mustRegisterFlagCompletion(vmProvisionCmd, "environment", fileCompletion)
	mustRegisterFlagCompletion(vmMigrateCmd, "pool", destinationPools)
}
