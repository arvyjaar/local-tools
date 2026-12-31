package web

import "local-tools/internal/ui"

// base is the address below which the section serves everything.
const base = "/s3"

// Section is the S3 entry of the navigation.
var Section = ui.Section{Icon: "bucket", Name: "S3", Path: base + "/"}

func browseURL(prefix string) string {
	return browseQueryURL(prefix, "")
}

// browseQueryURL is the address of folder prefix, showing the search results for query if set.
func browseQueryURL(prefix, query string) string {
	var params []string
	if prefix != "" {
		params = append(params, "prefix", prefix)
	}

	if query != "" {
		params = append(params, "q", query)
	}

	if len(params) == 0 {
		return base + "/"
	}

	return ui.WithQuery(base+"/", params...)
}
