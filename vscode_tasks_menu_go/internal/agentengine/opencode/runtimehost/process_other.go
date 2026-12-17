//go:build !linux || (!amd64 && !arm64)

package runtimehost

type ProcessEvidence struct { StartMarker, BinarySHA256 string; UID uint32; MountNS, NetNS, PIDNS, UserNS, Cgroup string }
type PinnedProcess struct{Evidence ProcessEvidence}
func ObserveProcess(int)(ProcessEvidence,error){return ProcessEvidence{},ErrBoundary}
func PinProcess(ProcessIdentity,uint32)(*PinnedProcess,error){return nil,ErrBoundary}
func(*PinnedProcess)Terminate()error{return ErrBoundary}
func(*PinnedProcess)Close()error{return nil}
