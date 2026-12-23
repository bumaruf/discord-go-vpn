package sharelink

// The data channel, which the browser opens: text is one of these messages as JSON, binary is the
// file, in order. site/public/share-link.js speaks the other side.
//
//	app -> page: file, then after the page's start the bytes, then end
//	page -> app: start, ack as it writes, done once the whole file is written
//	either:      stop, then the connection closes
//
// Closing drops what is still on its way, so whoever says the last word lets it leave first.
const (
	msgFile  = "file"
	msgStart = "start"
	msgAck   = "ack"
	msgEnd   = "end"
	msgDone  = "done"
	msgStop  = "stop"
)

// Why a side stops.
const (
	stopCancelled = "cancelled"
	// stopReplaced: the link was opened again before this visit started its download.
	stopReplaced = "replaced"
	// stopFileChanged: the file is not the one the link offers anymore.
	stopFileChanged = "file_changed"
	// stopStalled: the download barely advanced, and the link goes back to waiting for a visit.
	stopStalled = "stalled"
	// stopDisk: the page could not write the file.
	stopDisk = "disk"
	// stopTooLarge: the browser can't write to the disk, and the file doesn't fit in its memory.
	stopTooLarge = "too_large"
)

// message is any of the messages; a type fills only its own fields.
type message struct {
	Type string `json:"type"`
	// Of file. Files is how many files a .zip made for the link holds.
	Name       string     `json:"name,omitempty"`
	Size       *int64     `json:"size,omitempty"`
	Files      int        `json:"files,omitempty"`
	Connection Connection `json:"connection,omitempty"`
	// Of start and of the page's stop: the browser and its system, for the sender's report.
	Browser string `json:"browser,omitempty"`
	// Of ack: how much the page has written.
	Bytes int64 `json:"bytes,omitempty"`
	// Of end.
	SHA256 string `json:"sha256,omitempty"`
	// Of stop.
	Reason string `json:"reason,omitempty"`
}
