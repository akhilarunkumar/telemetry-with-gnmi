package collector

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	pb "github.com/openconfig/gnmi/proto/gnmi"
)

// OutputHandler processes gNMI subscribe responses.
type OutputHandler interface {
	Handle(resp *pb.SubscribeResponse) error
	Close() error
}

// MetricEntry is the JSON-serializable form of a single gNMI update.
type MetricEntry struct {
	Timestamp string      `json:"timestamp"`
	Path      string      `json:"path"`
	Value     interface{} `json:"value"`
}

// --- Stdout handler ---

// StdoutHandler writes JSON-formatted metrics to stdout.
type StdoutHandler struct {
	enc *json.Encoder
}

func NewStdoutHandler() *StdoutHandler {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return &StdoutHandler{enc: enc}
}

func (h *StdoutHandler) Handle(resp *pb.SubscribeResponse) error {
	notif := resp.GetUpdate()
	if notif == nil {
		return nil
	}
	entries := notificationToEntries(notif)
	for _, e := range entries {
		if err := h.enc.Encode(e); err != nil {
			return fmt.Errorf("stdout encode: %w", err)
		}
	}
	return nil
}

func (h *StdoutHandler) Close() error { return nil }

// --- File handler ---

// FileHandler writes JSONL (one JSON object per line) to a file.
type FileHandler struct {
	f   *os.File
	enc *json.Encoder
}

func NewFileHandler(path string) (*FileHandler, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("open output file: %w", err)
	}
	return &FileHandler{f: f, enc: json.NewEncoder(f)}, nil
}

func (h *FileHandler) Handle(resp *pb.SubscribeResponse) error {
	notif := resp.GetUpdate()
	if notif == nil {
		return nil
	}
	entries := notificationToEntries(notif)
	for _, e := range entries {
		if err := h.enc.Encode(e); err != nil {
			return fmt.Errorf("file encode: %w", err)
		}
	}
	return nil
}

func (h *FileHandler) Close() error {
	if h.f != nil {
		return h.f.Close()
	}
	return nil
}

// --- Helpers ---

func notificationToEntries(notif *pb.Notification) []MetricEntry {
	ts := time.Unix(0, notif.GetTimestamp()).UTC().Format(time.RFC3339Nano)
	entries := make([]MetricEntry, 0, len(notif.GetUpdate()))
	for _, u := range notif.GetUpdate() {
		entries = append(entries, MetricEntry{
			Timestamp: ts,
			Path:      pathToString(u.GetPath()),
			Value:     typedValueToInterface(u.GetVal()),
		})
	}
	return entries
}

func pathToString(p *pb.Path) string {
	if p == nil {
		return "/"
	}
	var parts []string
	for _, e := range p.GetElem() {
		s := e.GetName()
		for k, v := range e.GetKey() {
			s += "[" + k + "=" + v + "]"
		}
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return "/"
	}
	return "/" + strings.Join(parts, "/")
}

func typedValueToInterface(tv *pb.TypedValue) interface{} {
	if tv == nil {
		return nil
	}
	switch v := tv.GetValue().(type) {
	case *pb.TypedValue_StringVal:
		return v.StringVal
	case *pb.TypedValue_IntVal:
		return v.IntVal
	case *pb.TypedValue_UintVal:
		return v.UintVal
	case *pb.TypedValue_BoolVal:
		return v.BoolVal
	case *pb.TypedValue_FloatVal:
		return v.FloatVal
	case *pb.TypedValue_DoubleVal:
		return v.DoubleVal
	case *pb.TypedValue_BytesVal:
		return v.BytesVal
	case *pb.TypedValue_JsonVal:
		return string(v.JsonVal)
	case *pb.TypedValue_JsonIetfVal:
		return string(v.JsonIetfVal)
	case *pb.TypedValue_AsciiVal:
		return v.AsciiVal
	default:
		return fmt.Sprintf("%v", tv.GetValue())
	}
}

// NewOutputHandler creates an OutputHandler based on config format and file path.
func NewOutputHandler(w io.Writer, format, filePath string) (OutputHandler, error) {
	if filePath != "" {
		return NewFileHandler(filePath)
	}
	// Default to stdout.
	return NewStdoutHandler(), nil
}
