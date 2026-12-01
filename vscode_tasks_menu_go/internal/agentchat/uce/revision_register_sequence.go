package uce

func sameStrings(a,b []string)bool{
 if len(a)!=len(b){return false}
 for i:=range a{if a[i]!=b[i]{return false}}
 return true
}

// Rebuild local register state from the edited program, not from staged
// exports of the predecessor. Qualified paste is independent of a local
// cut with the same name and never satisfies its required use.
func validateRevisedRegisterSequence(ops []Operation)error{
 type state struct{cut Operation;used,kept bool}
 local:=map[string]*state{}
 order:=[]string{}
 for _,op:=range ops{
  if op.Kind!=OpCut&&op.Kind!=OpPaste&&op.Kind!=OpKeep{continue}
  if len(op.Strings)!=1||!validRegisterName(op.Strings[0]){
   return newError(CodeSyntax,op.Line,op.ID,"invalid named register")
  }
  name:=op.Strings[0]
  switch op.Kind{
  case OpCut:
   if local[name]!=nil{return newError(CodeConflict,op.Line,op.ID,"duplicate cut in revised proposal")}
   local[name]=&state{cut:op};order=append(order,name)
  case OpPaste:
   qualified:=false
   for _,ref:=range op.Refs{if ref.Kind==RefProposal{qualified=true;break}}
   if qualified{continue}
   if local[name]==nil{return newError(CodeBadReference,op.Line,op.ID,"local paste requires preceding cut; otherwise use published P-qualified paste")}
   local[name].used=true
  case OpKeep:
   v:=local[name]
   if v==nil||v.kept{return newError(CodeConflict,op.Line,op.ID,"keep requires one preceding cut")}
   v.kept=true
  }
 }
 for _,name:=range order{
  v:=local[name];if !v.used{return newError(CodeConflict,v.cut.Line,v.cut.ID,"revised cut must have a local paste")}
 }
 return nil
}
