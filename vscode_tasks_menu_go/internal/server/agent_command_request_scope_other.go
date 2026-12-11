//go:build !linux && !darwin

package server

import "errors"

func commandRequestWorkspaceGeneration(root,projectID string)(string,error){
	return "",errors.New("reviewed command execution requires a supported workspace identity and turn lease")
}
