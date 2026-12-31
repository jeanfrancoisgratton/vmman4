// vmman4
// Original filename: src/cmd/completion_funcs.go
// Dynamic shell completion: the functions behind the commands' ValidArgsFunction and flag
// completions, offering the hypervisor's VM/pool/volume/snapshot names, and the saved
// connections and clusters, on TAB.
//
// The scripts from `vmman completion {bash|zsh}` call `vmman __complete <words>` on every TAB;
// cobra then parses that command line (global flags included, so -c/-C are honoured) and calls
// the completion function of the command being completed. Whatever goes to stdout is read by the
// shell as candidates, so nothing here may print to stdout: this is why completion opens its own
// libvirt connection instead of using shared.Connect2HVM(), which prints a banner. Errors go to
// stderr through cobra.CompErrorln (ignored by the shell, but shown when running
// `vmman __complete ...` by hand to debug).

package cmd

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"vmman4/cluster"
	"vmman4/connection"
	"vmman4/shared"

	"github.com/spf13/cobra"
	"libvirt.org/go/libvirt"
)

// completionTimeout caps how long a TAB waits on the hypervisor: an unreachable remote host must
// not freeze the shell until the TCP connection times out
var completionTimeout = 5 * time.Second

// nameInfo is one completion candidate. Desc is shown next to it by zsh (and bash, with
// descriptions on); State and Active let a command offer only the objects it can act on.
type nameInfo struct {
	Name   string
	Desc   string
	State  string
	Active bool
}

// hvLister fetches one kind of names from the hypervisor. It gets the positional arguments typed
// so far, for the names that depend on an earlier one (the volumes of the pool typed before...).
type hvLister func(conn *libvirt.Connect, args []string) ([]nameInfo, error)

// noPromptURI asks libvirt's ssh transports never to prompt (no_tty=1 runs ssh in BatchMode):
// a passphrase or host key prompt in the middle of a TAB would garble the command line
func noPromptURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || !strings.Contains(u.Scheme, "ssh") {
		return uri
	}
	q := u.Query()
	q.Set("no_tty", "1")
	u.RawQuery = q.Encode()
	return u.String()
}

// completionURI resolves the hypervisor URI from the global flags of the command line being
// completed (-c / -C), without printing anything
func completionURI() (string, error) {
	if err := connection.ResolveConnectionURI(); err != nil {
		return "", errors.New(err.ErrorNoColor())
	}
	return shared.ConnectURI, nil
}

// onHypervisor connects to uri and runs list, giving up after completionTimeout. On a timeout the
// goroutine is simply abandoned: the process exits right after the completion is written.
func onHypervisor(uri string, args []string, list hvLister) ([]nameInfo, error) {
	type result struct {
		names []nameInfo
		err   error
	}
	done := make(chan result, 1)
	go func() {
		conn, err := libvirt.NewConnect(noPromptURI(uri))
		if err != nil {
			done <- result{nil, err}
			return
		}
		defer conn.Close()
		names, err := list(conn, args)
		done <- result{names, err}
	}()
	select {
	case r := <-done:
		return r.names, r.err
	case <-time.After(completionTimeout):
		return nil, fmt.Errorf("no answer from %s after %s", uri, completionTimeout)
	}
}

// candidates turns names into cobra completions, sorted: those starting with what was typed so
// far, and that keep accepts (nil keeps them all)
func candidates(names []nameInfo, keep func(nameInfo) bool, toComplete string) []cobra.Completion {
	slices.SortFunc(names, func(a, b nameInfo) int { return strings.Compare(a.Name, b.Name) })
	var comps []cobra.Completion
	for _, n := range names {
		if (keep != nil && !keep(n)) || !strings.HasPrefix(n.Name, toComplete) {
			continue
		}
		if n.Desc != "" {
			comps = append(comps, cobra.CompletionWithDesc(n.Name, n.Desc))
		} else {
			comps = append(comps, n.Name)
		}
	}
	return comps
}

// hvNames completes one argument with names fetched from the hypervisor selected by -c / -C
func hvNames(list hvLister, keep func(nameInfo) bool) cobra.CompletionFunc {
	return func(_ *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		uri, err := completionURI()
		if err == nil {
			var names []nameInfo
			if names, err = onHypervisor(uri, args, list); err == nil {
				return candidates(names, keep, toComplete), cobra.ShellCompDirectiveNoFileComp
			}
		}
		cobra.CompErrorln(err.Error())
		return nil, cobra.ShellCompDirectiveError
	}
}

// ---- What the hypervisor lists ----

func domainState(state libvirt.DomainState) string {
	switch state {
	case libvirt.DOMAIN_RUNNING, libvirt.DOMAIN_BLOCKED:
		return "running"
	case libvirt.DOMAIN_PAUSED:
		return "paused"
	case libvirt.DOMAIN_SHUTDOWN:
		return "shutting down"
	case libvirt.DOMAIN_SHUTOFF:
		return "shut off"
	case libvirt.DOMAIN_CRASHED:
		return "crashed"
	case libvirt.DOMAIN_PMSUSPENDED:
		return "pmsuspended"
	default:
		return "no state"
	}
}

func listDomains(conn *libvirt.Connect, _ []string) ([]nameInfo, error) {
	doms, err := conn.ListAllDomains(0)
	if err != nil {
		return nil, err
	}
	names := make([]nameInfo, 0, len(doms))
	for _, d := range doms {
		name, nerr := d.GetName()
		state, _, _ := d.GetState()
		active, _ := d.IsActive()
		_ = d.Free()
		if nerr == nil {
			names = append(names, nameInfo{Name: name, Desc: domainState(state), State: domainState(state), Active: active})
		}
	}
	return names, nil
}

func listPools(conn *libvirt.Connect, _ []string) ([]nameInfo, error) {
	pools, err := conn.ListAllStoragePools(0)
	if err != nil {
		return nil, err
	}
	names := make([]nameInfo, 0, len(pools))
	for i := range pools {
		p := &pools[i]
		name, nerr := p.GetName()
		active, _ := p.IsActive()
		state := "unknown"
		if info, ierr := p.GetInfo(); ierr == nil {
			state = shared.PoolStateString(info.State)
		}
		desc := state
		if path := shared.PoolTargetPath(p); path != "" {
			desc += ", " + path
		}
		_ = p.Free()
		if nerr == nil {
			names = append(names, nameInfo{Name: name, Desc: desc, State: state, Active: active})
		}
	}
	return names, nil
}

// volumesIn lists the volumes of the pool given as positional argument #poolArg
func volumesIn(poolArg int) hvLister {
	return func(conn *libvirt.Connect, args []string) ([]nameInfo, error) {
		if poolArg >= len(args) {
			return nil, nil
		}
		pool, err := conn.LookupStoragePoolByName(args[poolArg])
		if err != nil {
			return nil, err
		}
		defer pool.Free()
		vols, err := pool.ListAllStorageVolumes(0)
		if err != nil {
			return nil, err
		}
		names := make([]nameInfo, 0, len(vols))
		for _, v := range vols {
			name, nerr := v.GetName()
			desc := ""
			if info, ierr := v.GetInfo(); ierr == nil {
				desc = fmt.Sprintf("%.1f GiB", float64(info.Capacity)/(1<<30))
			}
			_ = v.Free()
			if nerr == nil {
				names = append(names, nameInfo{Name: name, Desc: desc})
			}
		}
		return names, nil
	}
}

// snapshotsOf lists the snapshots of the VM given as positional argument #vmArg
func snapshotsOf(vmArg int) hvLister {
	return func(conn *libvirt.Connect, args []string) ([]nameInfo, error) {
		if vmArg >= len(args) {
			return nil, nil
		}
		dom, err := conn.LookupDomainByName(args[vmArg])
		if err != nil {
			return nil, err
		}
		defer dom.Free()
		snaps, err := dom.ListAllSnapshots(0)
		if err != nil {
			return nil, err
		}
		names := make([]nameInfo, 0, len(snaps))
		for _, s := range snaps {
			name, nerr := s.GetName()
			desc := ""
			if current, _ := s.IsCurrent(0); current {
				desc = "current"
			}
			_ = s.Free()
			if nerr == nil {
				names = append(names, nameInfo{Name: name, Desc: desc})
			}
		}
		return names, nil
	}
}

// State filters, so that e.g. `vm start` only offers shut off VMs

func isActive(n nameInfo) bool   { return n.Active }
func isInactive(n nameInfo) bool { return !n.Active }
func isRunning(n nameInfo) bool  { return n.State == "running" }
func isPaused(n nameInfo) bool   { return n.State == "paused" }

func domainNames(keep func(nameInfo) bool) cobra.CompletionFunc { return hvNames(listDomains, keep) }
func poolNames(keep func(nameInfo) bool) cobra.CompletionFunc   { return hvNames(listPools, keep) }
func volumeNames(poolArg int) cobra.CompletionFunc              { return hvNames(volumesIn(poolArg), nil) }
func snapshotNames(vmArg int) cobra.CompletionFunc              { return hvNames(snapshotsOf(vmArg), nil) }

// destinationPools completes `vm migrate -p`: the active pools of the destination hypervisor,
// once DEST_CONNECTION (the first positional argument) has been typed
func destinationPools(_ *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	if len(args) == 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	uri, err := connection.ConnectionURI(args[0])
	if err == nil {
		var names []nameInfo
		if names, err = onHypervisor(uri, args, listPools); err == nil {
			return candidates(names, isActive, toComplete), cobra.ShellCompDirectiveNoFileComp
		}
	}
	cobra.CompErrorln(err.Error())
	return nil, cobra.ShellCompDirectiveError
}

// ---- What the config files list ----

// connectionNames completes the saved connections (-c, conn rm/info, vm migrate's destination)
func connectionNames(_ *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	conns, cerr := connection.Names()
	if cerr != nil {
		cobra.CompErrorln(cerr.ErrorNoColor())
		return nil, cobra.ShellCompDirectiveError
	}
	names := make([]nameInfo, 0, len(conns))
	for _, c := range conns {
		desc := c.Host
		if c.User != "" && c.Host != "" {
			desc = c.User + "@" + c.Host
		}
		if c.Comments != "" {
			desc = strings.TrimSpace(desc + " (" + c.Comments + ")")
		}
		names = append(names, nameInfo{Name: c.Name, Desc: desc})
	}
	return candidates(names, nil, toComplete), cobra.ShellCompDirectiveNoFileComp
}

// clusterNames completes the clusters defined for the hypervisor selected by -c
func clusterNames(_ *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
	clusters, cerr := cluster.Names()
	if cerr != nil {
		cobra.CompErrorln(cerr.ErrorNoColor())
		return nil, cobra.ShellCompDirectiveError
	}
	names := make([]nameInfo, 0, len(clusters))
	for name, nodes := range clusters {
		names = append(names, nameInfo{Name: name, Desc: strings.Join(nodes, ", ")})
	}
	return candidates(names, nil, toComplete), cobra.ShellCompDirectiveNoFileComp
}

// ---- Generic building blocks ----

// noCompletion offers nothing, not even files: for new names (rename's NEW...), numbers and free text
var noCompletion = cobra.NoFileCompletions

// fileCompletion lets the shell complete host file names
func fileCompletion(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveDefault
}

// dirCompletion lets the shell complete host directory names
func dirCompletion(*cobra.Command, []string, string) ([]cobra.Completion, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveFilterDirs
}

// completeArgs completes positional arguments with one completion function per position;
// arguments past the last one get no completion at all
func completeArgs(perArg ...cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) >= len(perArg) {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return perArg[len(args)](cmd, args, toComplete)
	}
}

// completeVariadic is completeArgs, except that its last completion function also covers every
// argument after it, without offering again the names already typed (`vm rm a b <TAB>` skips a and b)
func completeVariadic(perArg ...cobra.CompletionFunc) cobra.CompletionFunc {
	last := len(perArg) - 1
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if len(args) < last {
			return perArg[len(args)](cmd, args, toComplete)
		}
		comps, directive := perArg[last](cmd, args, toComplete)
		return without(comps, args[last:]), directive
	}
}

// without drops from comps the candidates named in names
func without(comps []cobra.Completion, names []string) []cobra.Completion {
	var kept []cobra.Completion
	for _, c := range comps {
		name, _, _ := strings.Cut(c, "\t")
		if !slices.Contains(names, name) {
			kept = append(kept, c)
		}
	}
	return kept
}

// completeTrailingTarget completes the commands whose target comes last, after `fixed` free-form
// arguments then one optional one: `vm setvmem MIN [MAX] VM` (fixed=1), `cluster snaprev [SNAP]
// CLUSTER` (fixed=0). The free-form arguments get no completion; the target is offered at both
// positions it can take, unless the argument typed at the first one already is a target, in
// which case the command line is complete.
func completeTrailingTarget(fixed int, target cobra.CompletionFunc) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		switch {
		case len(args) < fixed || len(args) > fixed+1:
			return nil, cobra.ShellCompDirectiveNoFileComp
		case len(args) == fixed:
			return target(cmd, args, toComplete)
		}
		comps, directive := target(cmd, args, "")
		if directive == cobra.ShellCompDirectiveError {
			return nil, directive
		}
		var kept []cobra.Completion
		for _, c := range comps {
			name, _, _ := strings.Cut(c, "\t")
			if name == args[fixed] {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			if strings.HasPrefix(name, toComplete) {
				kept = append(kept, c)
			}
		}
		return kept, directive
	}
}

// mustRegisterFlagCompletion registers a flag's completion function; it can only fail on a
// programming error (unknown flag), caught by the tests
func mustRegisterFlagCompletion(cmd *cobra.Command, flag string, fn cobra.CompletionFunc) {
	if err := cmd.RegisterFlagCompletionFunc(flag, fn); err != nil {
		panic(err)
	}
}
