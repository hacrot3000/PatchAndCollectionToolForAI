//go:build !linux || (!amd64 && !arm64)

package netns
import("context";"net")
func Pin(string)(Ref,error){return Ref{},ErrBoundary}
func Run(context.Context,Ref,func()error)error{return ErrBoundary}
func Verify(context.Context,Ref)error{return ErrBoundary}
func Listen(context.Context,Ref,uint16)(net.Listener,error){return nil,ErrBoundary}
func Dial(context.Context,Ref,uint16)(net.Conn,error){return nil,ErrBoundary}
