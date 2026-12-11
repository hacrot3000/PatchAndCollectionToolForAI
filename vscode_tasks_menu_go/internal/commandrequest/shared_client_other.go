//go:build !linux

package commandrequest

import (
 "context"
 "errors"
)

type SharedExecutorClient struct{}
func NewSharedExecutorClient(string)(*SharedExecutorClient,error){return nil,errors.New("shared supervisor is Linux only")}
func(*SharedExecutorClient) Resolve(context.Context,SharedBinding)(SharedResolution,error){return SharedResolution{},errors.New("shared supervisor unavailable")}
func(*SharedExecutorClient) Execute(context.Context,Entry,Scope)(ExecutionReceipt,error){return ExecutionReceipt{},errors.New("shared supervisor unavailable")}

func(*SharedExecutorClient) LiveTail(context.Context,Entry,Scope)(LiveConsoleTail,error){return LiveConsoleTail{},errors.New("shared supervisor unavailable")}
