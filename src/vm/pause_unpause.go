// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/vm/pause_unpause.go
// Original timestamp: 2026/12/17

package vm

import (
	"fmt"

	"vmman4/connection"
	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"libvirt.org/go/libvirt"
)

// PauseVM : pauses (suspends the vCPUs of) one or many running VMs
func PauseVM(args []string) *ce.CustomError {
	if err := connection.ResolveConnectionURI(); err != nil {
		return err
	}
	conn, err := shared.Connect2HVM()
	if err != nil {
		return err
	}
	defer conn.Close()

	for _, vmname := range args {
		if err := pauseDomain(conn, vmname); err != nil {
			return err
		}
	}
	return nil
}

// UnpauseVM : resumes one or many paused VMs
func UnpauseVM(args []string) *ce.CustomError {
	if err := connection.ResolveConnectionURI(); err != nil {
		return err
	}
	conn, err := shared.Connect2HVM()
	if err != nil {
		return err
	}
	defer conn.Close()

	for _, vmname := range args {
		if err := unpauseDomain(conn, vmname); err != nil {
			return err
		}
	}
	return nil
}

// pauseDomain : pauses a single VM. Only a running (or blocked) domain can be paused
func pauseDomain(conn *libvirt.Connect, vmname string) *ce.CustomError {
	domain, err := shared.GetDomain(conn, vmname)
	if err != nil {
		return err
	}
	defer domain.Free()

	state, _, serr := domain.GetState()
	if serr != nil {
		return &ce.CustomError{Title: "Could not get the state of " + vmname, Message: serr.Error()}
	}

	switch state {
	case libvirt.DOMAIN_RUNNING, libvirt.DOMAIN_BLOCKED:
		if serr := domain.Suspend(); serr != nil {
			return &ce.CustomError{Title: "Could not pause " + vmname, Message: serr.Error()}
		}
		if !shared.QuietOutput {
			fmt.Println(hftx.EnabledSign("Domain " + vmname + hftx.Brown(" paused")))
		}
	case libvirt.DOMAIN_PAUSED:
		fmt.Println(hftx.WarningSign("Domain " + vmname + " is already paused"))
	default:
		fmt.Println(hftx.WarningSign("Domain " + vmname + " is not running; cannot pause it"))
	}
	return nil
}

// unpauseDomain : resumes a single VM. Only a paused domain can be resumed
func unpauseDomain(conn *libvirt.Connect, vmname string) *ce.CustomError {
	domain, err := shared.GetDomain(conn, vmname)
	if err != nil {
		return err
	}
	defer domain.Free()

	state, _, serr := domain.GetState()
	if serr != nil {
		return &ce.CustomError{Title: "Could not get the state of " + vmname, Message: serr.Error()}
	}

	if state != libvirt.DOMAIN_PAUSED {
		fmt.Println(hftx.WarningSign("Domain " + vmname + " is not paused"))
		return nil
	}
	if serr := domain.Resume(); serr != nil {
		return &ce.CustomError{Title: "Could not unpause " + vmname, Message: serr.Error()}
	}
	if !shared.QuietOutput {
		fmt.Println(hftx.EnabledSign("Domain " + vmname + hftx.Green(" unpaused")))
	}
	return nil
}
