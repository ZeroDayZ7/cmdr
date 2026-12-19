package system

// Options controls a filesystem scan. Callback receives entries as soon as
// they are discovered, allowing callers to serialize a report without retaining
// the complete entry set in memory.
type Options struct {
	Root       string
	Exclusions *Exclusions
	OnEntry    func(Entry) error
	OnError    func(ScanError) error
	OnSkip     func(path string, isDirectory bool) error
}
