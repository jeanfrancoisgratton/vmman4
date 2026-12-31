// vmman4
// Original filename: src/cmd/completion_test.go
// Shell completion, end to end through cobra's `__complete` command, against libvirt's built-in
// test driver: test:///<path> serves the fake hypervisor described in testdata/hypervisor.xml
// (VMs in various states, pools, volumes, snapshots), so no real hypervisor is needed.

package cmd

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"vmman4/shared"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"libvirt.org/go/libvirt"
)

const noFiles, files, dirs, failed = ":4", ":0", ":16", ":1"

func fixtureURI(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("testdata", "hypervisor.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return "test://" + path
}

// isolateHome points HOME to a temporary config directory holding two connections, two files that
// are not connections, and clusters for the "local" and "oslo" hypervisor keys
func isolateHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".config", "JFG", "vmman4")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"oslo.json":          `{"connectionName": "oslo", "connectionHost": "oslo.example.net", "connectionUser": "root", "connectionComments": "lab"}`,
		"local.json":         `{"connectionName": "localhost", "connectionUser": ""}`,
		"env.json":           `{"poolName": "default", "cidr": "10.0.0.0/24"}`,
		"vmspec.sample.json": `{"name": "sample"}`,
		"clusters.json":      `{"local": {"k8s": ["web01", "web02"], "db": ["db01"]}, "oslo": {"remote": ["x1"]}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// resetFlags puts every flag back to its default: cobra keeps flag values across Execute() calls
func resetFlags() {
	reset := func(fs *pflag.FlagSet) {
		fs.VisitAll(func(f *pflag.Flag) {
			_ = f.Value.Set(f.DefValue)
			f.Changed = false
		})
	}
	reset(rootCmd.PersistentFlags())
	reset(rootCmd.Flags())
	walk(rootCmd, func(c *cobra.Command, _ []string) {
		reset(c.Flags())
		reset(c.PersistentFlags())
	})
	shared.ConnectionFilename, shared.ConnectURI = "", "qemu:///system"
}

func walk(c *cobra.Command, fn func(*cobra.Command, []string), path ...string) {
	for _, sub := range c.Commands() {
		p := append(slices.Clone(path), sub.Name())
		fn(sub, p)
		walk(sub, fn, p...)
	}
}

// capture redirects *stream (os.Stdout or os.Stderr) while fn runs, and returns what was written
func capture(t *testing.T, stream **os.File, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := *stream
	*stream = w
	read := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		read <- string(b)
	}()
	fn()
	w.Close()
	*stream = saved
	return <-read
}

// completeWithStderr runs what the shell runs on TAB, `vmman __complete <words...>` (the last word
// being the one under completion) against the fake hypervisor, and returns the candidates, their
// descriptions, the directive and stderr. Everything written to stdout must be a candidate or the
// directive: the shell reads it all as candidates.
func completeWithStderr(t *testing.T, words ...string) ([]string, map[string]string, string, string) {
	t.Helper()
	resetFlags()
	t.Cleanup(resetFlags)

	var err error
	var out string
	stderr := capture(t, &os.Stderr, func() {
		out = capture(t, &os.Stdout, func() {
			rootCmd.SetArgs(append([]string{cobra.ShellCompRequestCmd, "-C", fixtureURI(t)}, words...))
			err = rootCmd.Execute()
		})
	})
	if err != nil {
		t.Fatalf("__complete %q: %v (output %q)", words, err, out)
	}

	lines := strings.Split(strings.TrimSpace(out), "\n")
	directive := lines[len(lines)-1]
	if !strings.HasPrefix(directive, ":") {
		t.Fatalf("__complete %q: output %q does not end with the directive", words, out)
	}
	var names []string
	descs := map[string]string{}
	for _, l := range lines[:len(lines)-1] {
		name, desc, _ := strings.Cut(l, "\t")
		names = append(names, name)
		descs[name] = desc
	}
	return names, descs, directive, stderr
}

func complete(t *testing.T, words ...string) ([]string, map[string]string, string) {
	t.Helper()
	names, descs, directive, _ := completeWithStderr(t, words...)
	return names, descs, directive
}

type completionCase struct {
	words []string
	want  []string
}

func checkCompletions(t *testing.T, cases []completionCase) {
	t.Helper()
	for _, c := range cases {
		got, _, _ := complete(t, c.words...)
		if !slices.Equal(got, c.want) {
			t.Errorf("vmman %s<TAB> = %q; want %q", strings.Join(c.words, " "), got, c.want)
		}
	}
}

func TestCompletionOffersHypervisorResources(t *testing.T) {
	isolateHome(t)
	// Fixture: web01 running (snapshots baseline, patched=current), web02 paused, db01 shut off;
	// pools default (db01.qcow2, web01.qcow2) and fast, both active
	checkCompletions(t, []completionCase{
		// Only the VMs the command can act on
		{[]string{"vm", "start", ""}, []string{"db01"}},
		{[]string{"start", ""}, []string{"db01"}},
		{[]string{"vm", "stop", ""}, []string{"web01", "web02"}},
		{[]string{"vm", "reset", ""}, []string{"web01", "web02"}},
		{[]string{"vm", "pause", ""}, []string{"web01"}},
		{[]string{"vm", "unpause", ""}, []string{"web02"}},
		{[]string{"vm", "console", ""}, []string{"web01", "web02"}},
		{[]string{"vm", "info", "w"}, []string{"web01", "web02"}},
		// Fixed-arity commands stop; variadic ones do not offer again what was already typed
		{[]string{"vm", "info", "web01", ""}, nil},
		{[]string{"vm", "rename", "web01", ""}, nil},
		{[]string{"vm", "rm", "web01", ""}, []string{"db01", "web02"}},
		{[]string{"snap", "ls", "web01", ""}, []string{"db01", "web02"}},
		{[]string{"cluster", "define", "web01", ""}, []string{"db01", "web02"}},
		// The target comes last, after numbers, files, IPs...
		{[]string{"vm", "setvcpus", ""}, nil},
		{[]string{"vm", "setvcpus", "4", "d"}, []string{"db01"}},
		{[]string{"vm", "dumpxml", "out.xml", "d"}, []string{"db01"}},
		{[]string{"vm", "provision", "10.0.0.5", ""}, []string{"db01", "web01", "web02"}},
		{[]string{"vm", "provision", "10.0.0.5", "web01", ""}, nil},
		{[]string{"vm", "migrate", "oslo", "w"}, []string{"web01", "web02"}},
		{[]string{"vm", "migrate", "oslo", "web01", ""}, nil},
		// ... including after an optional argument
		{[]string{"vm", "setvmem", ""}, nil},
		{[]string{"vm", "setvmem", "2048", ""}, []string{"db01", "web01", "web02"}},
		{[]string{"vm", "setvmem", "2048", "4096", "w"}, []string{"web01", "web02"}},
		{[]string{"vm", "setvmem", "2048", "web01", ""}, nil},
		{[]string{"vm", "setvmem", "2048", "4096", "web01", ""}, nil},
		// Snapshots of the VM typed before them
		{[]string{"snap", "revert", "web01", ""}, []string{"baseline", "patched"}},
		{[]string{"snap", "rm", "w"}, []string{"web01", "web02"}},
		{[]string{"snap", "dumpxml", "web01", "p"}, []string{"patched"}},
		{[]string{"snap", "create", "web01", ""}, nil},
		{[]string{"snap", "create", "web01", "newsnap", ""}, []string{"baseline", "patched"}},
		{[]string{"snap", "revert", "db01", ""}, nil},
		// Pools, and the volumes of the pool typed before them
		{[]string{"pool", "info", ""}, []string{"default", "fast"}},
		{[]string{"pool", "stop", ""}, []string{"default", "fast"}},
		{[]string{"pool", "start", ""}, nil},
		{[]string{"pool", "rm", "default", ""}, []string{"fast"}},
		{[]string{"pool", "dumpxml", "out.xml", "f"}, []string{"fast"}},
		{[]string{"vol", "ls", ""}, []string{"default", "fast"}},
		{[]string{"vol", "create", "20", ""}, []string{"default", "fast"}},
		{[]string{"vol", "create", "20", "default", ""}, nil},
		{[]string{"vol", "attach", "web01", "default", ""}, []string{"db01.qcow2", "web01.qcow2"}},
		{[]string{"vol", "rm", "default", "web01.qcow2", ""}, []string{"db01.qcow2"}},
		{[]string{"vol", "rm", "fast", ""}, nil},
	})
}

func TestCompletionDescriptions(t *testing.T) {
	isolateHome(t)
	for _, c := range []struct {
		words      []string
		name, desc string
	}{
		{[]string{"vm", "stop", ""}, "web02", "paused"},
		{[]string{"snap", "revert", "web01", ""}, "patched", "current"},
		{[]string{"vol", "attach", "web01", "default", ""}, "web01.qcow2", "20.0 GiB"},
		{[]string{"pool", "info", ""}, "fast", "running, /data/fast"},
		{[]string{"conn", "info", ""}, "oslo", "root@oslo.example.net (lab)"},
		{[]string{"cluster", "start", ""}, "k8s", "web01, web02"},
	} {
		if _, descs, _ := complete(t, c.words...); descs[c.name] != c.desc {
			t.Errorf("vmman %s<TAB>: %s is described as %q; want %q", strings.Join(c.words, " "), c.name, descs[c.name], c.desc)
		}
	}
}

func TestCompletionOfConfigFiles(t *testing.T) {
	isolateHome(t)
	checkCompletions(t, []completionCase{
		// Connections: env.json, clusters.json and the sample files are not offered
		{[]string{"-c", ""}, []string{"local", "oslo"}},
		{[]string{"conn", "info", "o"}, []string{"oslo"}},
		{[]string{"conn", "rm", "local", ""}, []string{"oslo"}},
		{[]string{"vm", "migrate", ""}, []string{"local", "oslo"}},
		// Clusters of the hypervisor given by -c ("local" without it)
		{[]string{"cluster", "start", ""}, []string{"db", "k8s"}},
		{[]string{"-c", "oslo", "cluster", "start", ""}, []string{"remote"}},
		{[]string{"cluster", "rm", "k8s", ""}, nil},
		// [SNAPSHOT] CLUSTER: the cluster at either position, unless the first one already is a cluster
		{[]string{"cluster", "snaprev", ""}, []string{"db", "k8s"}},
		{[]string{"cluster", "snaprev", "k8s", ""}, nil},
		{[]string{"cluster", "snaprev", "baseline", "k"}, []string{"k8s"}},
		{[]string{"cluster", "snaprm", "baseline", "k8s", ""}, nil},
		// SNAPSHOT [PARENT] CLUSTER
		{[]string{"cluster", "snapset", ""}, nil},
		{[]string{"cluster", "snapset", "s1", ""}, []string{"db", "k8s"}},
		{[]string{"cluster", "snapset", "s1", "baseline", "k"}, []string{"k8s"}},
		// Fixed choices
		{[]string{"-C", ""}, []string{"qemu:///system", "qemu:///session"}},
	})
}

func TestCompletionDirectives(t *testing.T) {
	isolateHome(t)
	for _, c := range []struct {
		words     []string
		directive string
	}{
		{[]string{"vm", "list", ""}, noFiles},
		{[]string{"vm", "start", ""}, noFiles},
		{[]string{"vm", "setvcpus", ""}, noFiles},
		{[]string{"vm", "dumpxml", ""}, files},
		{[]string{"vm", "importxml", ""}, files},
		{[]string{"vm", "create", ""}, files},
		{[]string{"snap", "importxml", "web01", ""}, files},
		{[]string{"pool", "create", ""}, dirs},
		{[]string{"pool", "create", "/srv/pool", ""}, noFiles},
		{[]string{"pool", "importxml", ""}, files},
		// Flags
		{[]string{"vm", "provision", "-E", ""}, files},
		{[]string{"snap", "dumpxml", "-f", ""}, files},
		{[]string{"snap", "create", "-d", ""}, noFiles},
		{[]string{"conn", "add", "--host", ""}, noFiles},
		{[]string{"vm", "migrate", "-p", ""}, noFiles}, // no destination typed yet
	} {
		if _, _, directive := complete(t, c.words...); directive != c.directive {
			t.Errorf("vmman %s<TAB>: directive %s; want %s", strings.Join(c.words, " "), directive, c.directive)
		}
	}
}

// An unreachable hypervisor yields no candidates and nothing but the directive on stdout; the
// reason goes to stderr
func TestCompletionFailsQuietly(t *testing.T) {
	isolateHome(t)
	got, _, directive, stderr := completeWithStderr(t, "-C", "test:///no/such/hypervisor.xml", "vm", "start", "")
	if len(got) != 0 || directive != failed {
		t.Errorf("unreachable hypervisor: vm start <TAB> = %q %s; want nothing, %s", got, directive, failed)
	}
	if !strings.Contains(stderr, "hypervisor.xml") {
		t.Errorf("unreachable hypervisor: stderr = %q; want the libvirt error", stderr)
	}
}

// Completing a command's name must neither reach the hypervisor nor run the root's
// PersistentPreRunE, which fails on an invalid VMMAN_DBSUPPORT
func TestCompletionOfCommandNames(t *testing.T) {
	isolateHome(t)
	t.Setenv("VMMAN_DBSUPPORT", "bogus")
	got, _, _ := complete(t, "-C", "test:///no/such/hypervisor.xml", "vm", "st")
	slices.Sort(got)
	if want := []string{"start", "startall", "stop", "stopall"}; !slices.Equal(got, want) {
		t.Errorf("vm st<TAB> = %q; want %q", got, want)
	}
}

func TestCompletionTimesOut(t *testing.T) {
	saved := completionTimeout
	completionTimeout = 100 * time.Millisecond
	t.Cleanup(func() { completionTimeout = saved })
	slow := func(*libvirt.Connect, []string) ([]nameInfo, error) {
		time.Sleep(time.Second)
		return nil, nil
	}
	if _, err := onHypervisor(fixtureURI(t), nil, slow); err == nil || !strings.Contains(err.Error(), "no answer") {
		t.Errorf("slow hypervisor: err = %v; want a timeout", err)
	}
}

func TestNoPromptURI(t *testing.T) {
	for uri, want := range map[string]string{
		"qemu+ssh://root@oslo/system":            "qemu+ssh://root@oslo/system?no_tty=1",
		"qemu+ssh://root@oslo/system?keyfile=/k": "qemu+ssh://root@oslo/system?keyfile=%2Fk&no_tty=1",
		"qemu+libssh2://root@oslo/system":        "qemu+libssh2://root@oslo/system?no_tty=1",
		"qemu:///system":                         "qemu:///system",
		"test:///default":                        "test:///default",
	} {
		if got := noPromptURI(uri); got != want {
			t.Errorf("noPromptURI(%q) = %q; want %q", uri, got, want)
		}
	}
}

// Every runnable command must decide what its arguments complete to: without a ValidArgsFunction,
// the shell falls back to completing file names, which is wrong for nearly all of vmman's commands
func TestEveryCommandHasCompletion(t *testing.T) {
	walk(rootCmd, func(c *cobra.Command, path []string) {
		if c.Runnable() && !c.Hidden && c.ValidArgsFunction == nil {
			t.Errorf("vmman %s has no ValidArgsFunction (use noCompletion if it takes no names)", strings.Join(path, " "))
		}
	})
}
