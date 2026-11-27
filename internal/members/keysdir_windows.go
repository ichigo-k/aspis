package members

import "os"

// checkOwnedByUs does nothing on Windows: members need a Linux/Mac server.
func checkOwnedByUs(os.FileInfo) error { return nil }
