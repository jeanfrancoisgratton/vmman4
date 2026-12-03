// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/cluster/vm_ops.go

package cluster

import (
	"vmman4/vm"

	ce "github.com/jeanfrancoisgratton/customError/v3"
)

// StartCluster starts every node in cluster, reusing vm's own start logic.
func StartCluster(cluster string) *ce.CustomError {
	nodes, cerr := nodesFor(cluster)
	if cerr != nil {
		return cerr
	}
	return vm.StartVM(nodes)
}

// StopCluster stops every node in cluster, reusing vm's own stop logic.
func StopCluster(cluster string) *ce.CustomError {
	nodes, cerr := nodesFor(cluster)
	if cerr != nil {
		return cerr
	}
	return vm.StopVM(nodes)
}

// ResetCluster power-cycles every node in cluster (stop then start), reusing
// the same mechanics as `vm reset`.
func ResetCluster(cluster string) *ce.CustomError {
	nodes, cerr := nodesFor(cluster)
	if cerr != nil {
		return cerr
	}
	return vm.ResetVM(nodes)
}
