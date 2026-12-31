// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/connection/list_info.go
// Original timestamp: 2026/05/20 08:09:45

package connection

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"vmman4/shared"

	ce "github.com/jeanfrancoisgratton/customError/v3"
	hf "github.com/jeanfrancoisgratton/helperFunctions/v5"
	hftx "github.com/jeanfrancoisgratton/helperFunctions/v5/terminalfx"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"
)

// ListConnections : list all connection files
func ListConnections() *ce.CustomError {
	var err error
	var dirFH *os.File
	var finfo, fileInfos []os.FileInfo

	// list environment files
	envdir := filepath.Join(os.Getenv("HOME"), ".config", "JFG", "vmman4")

	if dirFH, err = os.Open(envdir); err != nil {
		return &ce.CustomError{Title: "Unable to read config directory", Message: err.Error()}
	}
	defer dirFH.Close()

	if fileInfos, err = dirFH.Readdir(0); err != nil {
		return &ce.CustomError{Title: "Unable to read files in config directory", Message: err.Error()}
	}

	for _, info := range fileInfos {
		if !info.IsDir() && strings.HasSuffix(info.Name(), ".json") {
			finfo = append(finfo, info)
		}
	}

	fmt.Printf("\nNumber of environment files: %s\n\n", hftx.Green(fmt.Sprintf("%d", len(finfo))))

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"Environment file", "File size", "Modification time"})

	for _, fi := range finfo {
		if fi.Name() != "env.json" && fi.Name() != "clusters.json" {
			t.AppendRow([]any{fi.Name(), hf.SI(uint64(fi.Size())),
				fmt.Sprintf("%v", fi.ModTime().Format("2006/01/02 15:04:05"))})
		}
	}
	t.SortBy([]table.SortBy{
		{Name: "Environment file", Mode: table.Asc},
		{Name: "File size", Mode: table.Asc},
	})
	t.SetStyle(table.StyleColoredBlackOnYellowWhite)
	t.Style().Color.Header = text.Colors{text.FgHiWhite, text.Bg256Color(19)}
	t.Style().Format.Header = text.FormatDefault
	t.Style().Size.WidthMax = shared.TermWidth()

	t.Render()
	fmt.Println()

	return nil
}

// ExplainConnFile : list all information of given connection files
func ExplainConnFile(connfiles []string) *ce.CustomError {
	c := ConnectionType{}

	fmt.Printf("\nNumber of connection files: %s\n\n", hftx.Blue(strconv.Itoa(len(connfiles))))

	t := table.NewWriter()
	t.SetOutputMirror(os.Stdout)
	t.AppendHeader(table.Row{"Connection file", "Connection name", "Hostname", "User", "Comments"})

	for _, connfile := range connfiles {
		shared.ConnectionFilename = connfile
		if err := c.LoadConnectionInfo(); err != nil {
			return err
		} else {
			t.AppendRow([]interface{}{shared.ConnectionFilename, c.Name, c.Host, c.User, c.Comments})
		}
	}
	t.SortBy([]table.SortBy{
		{Name: "Connection file", Mode: table.Asc},
	})
	t.SetStyle(table.StyleColoredBlueWhiteOnBlack)
	t.Style().Format.Header = text.FormatDefault
	t.Render()

	fmt.Println()
	return nil
}

// Names returns the saved connections, for shell completion. Only the JSON files of the config
// directory that hold a connection are kept: env.json, clusters.json and the sample files live
// there too. Prints nothing.
func Names() ([]ConnectionType, *ce.CustomError) {
	dir := filepath.Join(os.Getenv("HOME"), ".config", "JFG", "vmman4")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, &ce.CustomError{Title: "Unable to read config directory", Message: err.Error()}
	}
	var conns []ConnectionType
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, rerr := os.ReadFile(filepath.Join(dir, e.Name()))
		if rerr != nil {
			continue
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(data, &fields) != nil {
			continue
		}
		if _, ok := fields["connectionName"]; !ok {
			continue
		}
		var ct ConnectionType
		if json.Unmarshal(data, &ct) != nil {
			continue
		}
		// -c takes the file name, which is what completion must offer
		ct.Name = strings.TrimSuffix(e.Name(), ".json")
		conns = append(conns, ct)
	}
	return conns, nil
}
