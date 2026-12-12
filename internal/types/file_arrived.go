package types

// The copy of the file.arrived type.
const (
	fileArrivedSummary   = "a file arrived at a path on this machine"
	fileArrivedDoc       = "A file arrived at a path on this machine. The event names the path; nothing checks that a file is there when the event is added or taken."
	fileArrivedPathDoc   = "the absolute path of the file that arrived"
	fileArrivedLabelDoc  = "a short free-form note about the file, such as where it came from"
	fileArrivedExample   = `{"path":"/nonexistent/scan-0001.pdf","label":"front desk scanner"}`
	fileArrivedTypeName  = "file.arrived"
	fileArrivedPathName  = "path"
	fileArrivedLabelName = "label"
)

func init() {
	register(Type{
		Name:    fileArrivedTypeName,
		Summary: fileArrivedSummary,
		Doc:     fileArrivedDoc,
		Fields: []Field{
			{Name: fileArrivedPathName, Kind: String, Required: true, NonEmpty: true, Doc: fileArrivedPathDoc},
			{Name: fileArrivedLabelName, Kind: String, Required: false, NonEmpty: false, Doc: fileArrivedLabelDoc},
		},
		Example: fileArrivedExample,
	})
}
