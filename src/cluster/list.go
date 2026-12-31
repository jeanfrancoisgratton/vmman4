// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/cluster/list.go

package cluster

import (
	"encoding/json"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	"github.com/jeanfrancoisgratton/helperFunctions/v5/prettyjson"
)

// ListClusters pretty-prints the contents of clusters.json.
func ListClusters() *ce.CustomError {
	cf, cerr := loadClustersFile()
	if cerr != nil {
		return cerr
	}

	jStream, err := json.Marshal(cf)
	if err != nil {
		return &ce.CustomError{Title: "Error marshaling JSON", Message: err.Error()}
	}

	if err := prettyjson.Print(jStream); err != nil {
		return &ce.CustomError{Title: "Error printing " + clustersFilePath(), Message: err.Error()}
	}
	return nil
}

// Names returns the clusters defined for the hypervisor implied by -c/--connectionfile, mapped to
// their nodes, for shell completion. Prints nothing.
func Names() (map[string][]string, *ce.CustomError) {
	cf, cerr := loadClustersFile()
	if cerr != nil {
		return nil, cerr
	}
	return cf[hypervisorKey()], nil
}
