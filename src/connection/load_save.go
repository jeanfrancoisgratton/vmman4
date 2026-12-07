// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/connection/load_save.go
// Original timestamp: 2026/05/19 20:05:24

package connection

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
)

func (ct *ConnectionType) SaveConnection() *ce.CustomError {
	jStream, err := json.MarshalIndent(ct, "", "  ")
	if err != nil {
		return &ce.CustomError{Title: "Error marshaling JSON", Message: err.Error()}
	}
	rcFile := filepath.Join(os.Getenv("HOME"), ".config", "JFG", "vmman4", ct.Name+".json")

	if err := os.WriteFile(rcFile, jStream, 0600); err != nil {
		return &ce.CustomError{Title: "Error writing file", Message: err.Error()}
	}

	return nil
}

// LoadConnectionInfo : the connection JSON file is unmarshalled and loaded in a variable
func (ct *ConnectionType) LoadConnectionInfo() *ce.CustomError {
	if !strings.HasSuffix(shared.ConnectionFilename, ".json") {
		shared.ConnectionFilename += ".json"
	}
	rcFile := filepath.Join(os.Getenv("HOME"), ".config", "JFG", "vmman4", shared.ConnectionFilename)
	rc2json, err := os.ReadFile(rcFile)
	if err != nil {
		return &ce.CustomError{Title: "Error reading file", Message: err.Error()}
	}
	err = json.Unmarshal(rc2json, &ct)
	if err != nil {
		return &ce.CustomError{Title: "Error unmarshalling file", Message: err.Error()}
	}

	return nil
}

// LoadConnectionInfoByName loads a saved hypervisor connection without
// modifying the process-wide connection selection.
func LoadConnectionInfoByName(name string) (ConnectionType, error) {
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\\`) {
		return ConnectionType{}, fmt.Errorf("invalid connection name %q", name)
	}
	filename := filepath.Join(os.Getenv("HOME"), ".config", "JFG", "vmman4", name+".json")
	data, err := os.ReadFile(filename)
	if err != nil {
		return ConnectionType{}, err
	}
	var ct ConnectionType
	if err := json.Unmarshal(data, &ct); err != nil {
		return ConnectionType{}, err
	}
	if ct.Name == "" {
		ct.Name = name
	}
	return ct, nil
}

// ConnectionURI returns the libvirt URI for a saved connection.
func ConnectionURI(name string) (string, error) {
	ct, err := LoadConnectionInfoByName(name)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(ct.Name, "localhost") || strings.EqualFold(name, "localhost") {
		return "qemu:///system", nil
	}
	if ct.User == "" || ct.Host == "" {
		return "", fmt.Errorf("connection %q must define both user and host", name)
	}
	return "qemu+ssh://" + ct.User + "@" + ct.Host + "/system", nil
}
