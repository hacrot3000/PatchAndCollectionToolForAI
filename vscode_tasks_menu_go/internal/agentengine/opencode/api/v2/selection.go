package v2

import (
 "context"
 "encoding/json"
 "net/http"
 "strings"
 "time"

 "bletonfc/vscode_tasks_menu/internal/agentengine"
)

// NativeModel uses V2 Model.Ref, not the V1 modelID field.
type NativeModel struct { ID string `json:"id"`; ProviderID string `json:"providerID"`; Variant string `json:"variant,omitempty"` }

func validSelectionID(s string,optional bool)bool{return (optional||s!="")&&len(s)<=256&&strings.TrimSpace(s)==s&&!strings.ContainsAny(s,"\x00\r\n")}
func nativeModel(m agentengine.ModelRef)(*NativeModel,error){
 if m==(agentengine.ModelRef{}){return nil,nil}
 if !validSelectionID(m.Model,false)||!validSelectionID(m.Provider,false)||!validSelectionID(m.Variant,true){return nil,ErrProtocol}
 return &NativeModel{ID:m.Model,ProviderID:m.Provider,Variant:m.Variant},nil
}

func(c *Client) CreateSelectedSession(ctx context.Context,id,title string,model agentengine.ModelRef,agent string)(string,error){
 if _,e:=sessionPath(id);e!=nil{return "",e}
 m,e:=nativeModel(model);if e!=nil||!validSelectionID(agent,true){return "",ErrProtocol}
 if e=c.Probe(ctx);e!=nil{return "",e};var result sessionEnvelope
 body:=struct{ID string `json:"id"`;Title string `json:"title,omitempty"`;Model *NativeModel `json:"model,omitempty"`;Agent string `json:"agent,omitempty"`}{id,title,m,agent}
 if e=c.json(ctx,http.MethodPost,"/api/session",body,&result);e!=nil{return "",e};if result.Data.ID!=id||result.Data.ParentID!=""{return "",ErrProtocol};return id,nil
}

// VerifySelection requires positive native evidence of each explicitly
// selected value. It does not infer the default agent/model when absent.
func(c *Client) VerifySelection(ctx context.Context,id string,loc SessionLocation,model agentengine.ModelRef,agent string)error{
 if e:=c.CheckRootSession(ctx,id,loc);e!=nil{return e}
 if model==(agentengine.ModelRef{})&&agent==""{return nil}
 m,e:=nativeModel(model);if e!=nil||!validSelectionID(agent,true){return ErrProtocol};p,_:=sessionPath(id)
 var out struct{Data struct{ID,ParentID,ProjectID,Agent string;Model *NativeModel;Location struct{Directory string}}}
 if e=c.json(ctx,http.MethodGet,p,nil,&out);e!=nil{return e};v:=out.Data
 if v.ID!=id||v.ParentID!=""||v.ProjectID!=loc.ProjectID||v.Location.Directory!=loc.Directory{return ErrIdentity}
 if m!=nil&&(v.Model==nil||*v.Model!=*m){return ErrProtocol};if agent!=""&&v.Agent!=agent{return ErrProtocol};return nil
}

func(c *Client) SwitchSelection(ctx context.Context,id string,change agentengine.SelectionChange)error{
 p,e:=sessionPath(id);if e!=nil{return e}
 m,e:=nativeModel(change.Model);if e!=nil||!validSelectionID(change.Agent,true)||(m==nil)==(change.Agent==""){return ErrProtocol}
 if e=c.Probe(ctx);e!=nil{return e};var payload []byte
 if m!=nil{p+="/model";payload,e=json.Marshal(struct{Model *NativeModel `json:"model"`}{m})}else{p+="/agent";payload,e=json.Marshal(struct{Agent string `json:"agent"`}{change.Agent})};if e!=nil{return ErrProtocol}
 ctx,cancel:=context.WithTimeout(ctx,20*time.Second);defer cancel();resp,e:=c.request(ctx,http.MethodPost,p,"application/json",payload);if e!=nil{return e};defer resp.Body.Close();if resp.StatusCode!=http.StatusNoContent{return ErrProtocol};return nil
}
