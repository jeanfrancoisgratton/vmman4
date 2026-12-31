// vmman4
// Written by J.F. Gratton <jean-francois@famillegratton.net>
// Original filename: src/cmd/snapshot_commands.go
// Original timestamp : 2026.09.12 18:58:48

package cmd

import (
	"fmt"
	"vmman4/snapshot"

	"github.com/spf13/cobra"
)

var snapCmd = &cobra.Command{
	Use:     "snapshot",
	Aliases: []string{"snap"},
	Short:   "Snapshot subcommands",
	Long:    `You need to provide one of the subcommands: ls, create, rm, revert`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("You need to provide one of the following subcommands: ls, create, rm or dumpxml")
	},
}

var snapLsCmd = &cobra.Command{
	Use:     "list <VM...>",
	Aliases: []string{"ls"},
	Example: "vmman snap list VM\nvmman snap list VM1 VM2",
	Short:   "Lists all snapshots for one or more VMs",
	Args:    cobra.MinimumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if err := snapshot.ListSnapshots(args, snapshot.SnapLsAsTree); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var snapCreateCmd = &cobra.Command{
	Use:     "create <VM> <SNAPSHOTNAME> [PARENTSNAP]",
	Aliases: []string{"add"},
	Example: "vmman snap create VM SNAPSHOTNAME [PARENTSNAP]",
	Short:   "Creates a snapshot SNAPSHOTNAME off the PARENTSNAP snapshot on VM",
	Long:    "If PARENTSNAP is not set, the current snapshot will be used",
	Args:    cobra.RangeArgs(2, 3),
	Run: func(cmd *cobra.Command, args []string) {
		pname := ""
		if len(args) > 2 {
			pname = args[2]
		}
		if err := snapshot.CreateSnapshot(args[0], args[1], pname); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var snapRevertCmd = &cobra.Command{
	Use:     "revert <VM> [SNAPSHOTNAME]",
	Aliases: []string{"set", "rev"},
	Example: "vmman snap revert VM [SNAPSHOTNAME]",
	Short:   "Reverts (sets) a VM to SNAPSHOTNAME",
	Long:    "If SNAPSHOTNAME is not set, the current snapshot will be used",
	Args:    cobra.RangeArgs(1, 2),
	Run: func(cmd *cobra.Command, args []string) {
		sname := ""
		if len(args) > 1 {
			sname = args[1]
		}
		if err := snapshot.RevertSnapshot(args[0], sname); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var snapRmCmd = &cobra.Command{
	Use:     "rm <VM> [SNAPSHOTNAME]",
	Aliases: []string{"remove"},
	Example: "vmman snap rm VM [SNAPSHOTNAME]",
	Short:   "Removes a snapshot (SNAPSHOTNAME) from a VM",
	Long:    "If SNAPSHOTNAME is not set, the current snapshot will be used",
	Args:    cobra.RangeArgs(1, 2),
	Run: func(cmd *cobra.Command, args []string) {
		sname := ""
		if len(args) > 1 {
			sname = args[1]
		}
		if err := snapshot.RemoveSnapshot(args[0], sname); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var snapImportXmlCmd = &cobra.Command{
	Use:     "importxml <VM> <XMLFILE>",
	Aliases: []string{"applyxml"},
	Example: "vmman snap importxml VM snapshot.xml",
	Short:   "Applies a snapshot definition XML file to a VM",
	Long:    "Defines the snapshot described by XMLFILE on VM. If a snapshot with the same name already exists, that snapshot and its descendants are deleted first. Any parent snapshot referenced by the XML must already exist.",
	Args:    cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if err := snapshot.ApplySnapshotXML(args[0], args[1]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var snapDumpXmlCmd = &cobra.Command{
	Use:     "dumpxml <VM> [SNAPSHOTNAME]",
	Aliases: []string{"dump", "xmldump"},
	Example: "vmman snap dumpxml VM [SNAPSHOTNAME] [-f filename] [-t]",
	Short:   "Dumps a snapshot's XML description",
	Long: `If SNAPSHOTNAME is not set, the current snapshot will be used. Without -f, the XML is printed to stdout.
	if -t is set, the full snapshot tree is dumped starting from its root snapshots, going downwards.
	With -t and -f, -f names an output directory; one XML file is written per snapshot.`,
	Args: cobra.RangeArgs(1, 2),
	Run: func(cmd *cobra.Command, args []string) {
		sname := ""
		if len(args) > 1 {
			sname = args[1]
		}
		if err := snapshot.DumpSnapshotXML(args[0], sname, snapshot.SnapDumpXMLFile); err != nil {
			fmt.Println(err.Error())
		}
	},
}

func init() {
	rootCmd.AddCommand(snapCmd)
	snapCmd.AddCommand(snapLsCmd, snapCreateCmd, snapRevertCmd, snapRmCmd, snapDumpXmlCmd, snapImportXmlCmd)

	snapLsCmd.Flags().BoolVarP(&snapshot.SnapLsAsTree, "tree", "x", false, "Render the snapshot hierarchy as a tree")

	snapCreateCmd.Flags().StringVarP(&snapshot.SnapCreateDescription, "description", "d", "", "Description to embed in the snapshot")

	snapRmCmd.Flags().BoolVarP(&snapshot.SnapRmWithChildren, "with-children", "k", false, "Also delete the snapshot's children")
	snapRmCmd.Flags().BoolVarP(&snapshot.SnapRmOnlyChildren, "only-children", "K", false, "Delete only the snapshot's children, keeping the snapshot itself")
	snapRmCmd.MarkFlagsMutuallyExclusive("with-children", "only-children")

	snapDumpXmlCmd.Flags().StringVarP(&snapshot.SnapDumpXMLFile, "file", "f", "", "Write XML to file instead of stdout")
	snapDumpXmlCmd.Flags().BoolVarP(&snapshot.SnapDumpFullTree, "tree", "t", false, "Dump the whole snapshot tree")

	// Shell completion: the VM first, then the snapshots of that VM
	snapCmd.ValidArgsFunction = noCompletion
	snapLsCmd.ValidArgsFunction = completeVariadic(domainNames(nil))
	snapCreateCmd.ValidArgsFunction = completeArgs(domainNames(nil), noCompletion, snapshotNames(0))
	snapRevertCmd.ValidArgsFunction = completeArgs(domainNames(nil), snapshotNames(0))
	snapRmCmd.ValidArgsFunction = completeArgs(domainNames(nil), snapshotNames(0))
	snapDumpXmlCmd.ValidArgsFunction = completeArgs(domainNames(nil), snapshotNames(0))
	snapImportXmlCmd.ValidArgsFunction = completeArgs(domainNames(nil), fileCompletion)
	mustRegisterFlagCompletion(snapCreateCmd, "description", noCompletion)
	mustRegisterFlagCompletion(snapDumpXmlCmd, "file", fileCompletion)
}
