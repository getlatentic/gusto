package runner

// SetIgnoreBatch makes check-ignore ask about n ignore files at a time, and returns what puts it back. A test that sets it does not
// run in parallel.
func SetIgnoreBatch(n int) (restore func()) {
	was := ignoreBatch
	ignoreBatch = n
	return func() { ignoreBatch = was }
}

// SetAveragePath makes a listing of changes hold n bytes of path for each entry it may hold, and returns what puts it back. A test
// that sets it does not run in parallel.
func SetAveragePath(n int) (restore func()) {
	was := mostAveragePath
	mostAveragePath = n
	return func() { mostAveragePath = was }
}
