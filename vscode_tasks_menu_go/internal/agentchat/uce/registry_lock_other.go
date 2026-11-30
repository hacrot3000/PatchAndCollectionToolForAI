//go:build !linux && !darwin

package uce

// As for Agent Store, these platforms use the shared process mutex only.
// Running multiple TaskDeck daemons against one UCE state directory is
// unsupported here. Do not advertise cross-process CAS on this platform.
func lockRegistryDir(dir string)(func(),error){return func(){},nil}
