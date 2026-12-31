// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/cmd/volume_commands.go

package cmd

import (
	"fmt"

	"vmman4/volume"

	"github.com/spf13/cobra"
)

// volCmd covers all the storage volume-related subcommands
var volCmd = &cobra.Command{
	Use:     "vol",
	Aliases: []string{"volume"},
	Short:   "Storage volume subcommands",
	Long:    `You need to provide one of the subcommands: ls, create, attach, rm.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("You need to provide one of the following subcommands: ls, create, attach or rm")
	},
}

var volLsCmd = &cobra.Command{
	Use:     "list [pool]",
	Aliases: []string{"ls"},
	Example: "vmman vol list\nvmman vol list default",
	Short:   "List storage volumes, optionally restricted to one pool",
	Args:    cobra.MaximumNArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		pool := ""
		if len(args) == 1 {
			pool = args[0]
		}
		if err := volume.ListVolumes(pool); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var volCreateCmd = &cobra.Command{
	Use:     "create <size_gb> <pool> <name>",
	Example: "vmman vol create 20 default my-vm.qcow2",
	Short:   "Create a new qcow2 volume in a storage pool",
	Args:    cobra.ExactArgs(3),
	Run: func(cmd *cobra.Command, args []string) {
		if err := volume.NewVolume(args[1], args[2], args[0]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var volAttachCmd = &cobra.Command{
	Use:     "attach <VM> <POOL> <VOL_NAME>",
	Aliases: []string{"att"},
	Example: "vmman vol attach myvm default my-extra-disk.qcow2",
	Short:   "Attach an existing storage volume to a VM as a new disk",
	Long:    `The VM is shut down first (gracefully, then forcefully after 15s) if it's running, since the disk is attached to the persistent, inactive domain config. The new disk is given the next free vd* target device on the virtio bus.`,
	Args:    cobra.ExactArgs(3),
	Run: func(cmd *cobra.Command, args []string) {
		if err := volume.AttachVolume(args[0], args[1], args[2]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

var volRemoveCmd = &cobra.Command{
	Use:     "rm <pool> <name...>",
	Aliases: []string{"remove", "destroy", "delete"},
	Example: "vmman vol rm default my-vm.qcow2",
	Short:   "Remove one or more volumes from a storage pool",
	Args:    cobra.MinimumNArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if err := volume.RemoveVolume(args[0], args[1:]); err != nil {
			fmt.Println(err.Error())
		}
	},
}

func init() {
	rootCmd.AddCommand(volCmd)
	volCmd.AddCommand(volLsCmd, volCreateCmd, volAttachCmd, volRemoveCmd)

	// Shell completion: volumes only live in active pools, and come from the pool typed before them
	volCmd.ValidArgsFunction = noCompletion
	volLsCmd.ValidArgsFunction = completeArgs(poolNames(isActive))
	volCreateCmd.ValidArgsFunction = completeArgs(noCompletion, poolNames(isActive), noCompletion)
	volAttachCmd.ValidArgsFunction = completeArgs(domainNames(nil), poolNames(isActive), volumeNames(1))
	volRemoveCmd.ValidArgsFunction = completeVariadic(poolNames(isActive), volumeNames(0))
}
