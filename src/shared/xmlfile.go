// vmman4
// Written by J.F.Gratton <jean-francois@famillegratton.net>
// Original filename: src/shared/xmlfile.go

package shared

import (
	"os"
	"strings"

	ce "github.com/jeanfrancoisgratton/customError/v3"
)

// ReadXMLFile reads an XML definition file. Mirroring the dumpxml commands,
// which append ".xml" to the output filename when missing, "foo" falls back
// to "foo.xml" when "foo" itself does not exist.
// Returns the file contents and the path actually read.
func ReadXMLFile(filename string) (string, string, *ce.CustomError) {
	path := filename
	if _, err := os.Stat(path); os.IsNotExist(err) && !strings.HasSuffix(path, ".xml") {
		if _, err := os.Stat(path + ".xml"); err == nil {
			path += ".xml"
		}
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return "", path, &ce.CustomError{Title: "Cannot read XML file " + filename, Message: err.Error()}
	}
	return string(data), path, nil
}
