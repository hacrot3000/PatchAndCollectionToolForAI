package server

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"bletonfc/vscode_tasks_menu/internal/agentchat"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucc"
	"bletonfc/vscode_tasks_menu/internal/agentchat/uce"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucm"
	"bletonfc/vscode_tasks_menu/internal/agentchat/ucr"
	"bletonfc/vscode_tasks_menu/internal/patchtool"
)

const agentJournalRecallKind byte = 'J'

type agentUCRRecallRequest struct {
	Collection string
	Ref        string
	RefKind    byte
	Operation  string // pin/unpin/pins, local-only; empty for recall
	Path       string
	Start      int
	End        int
}

func agentParseCompactRecall(raw string) (agentUCRRecallRequest, bool, error) {
	var args map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &args) != nil || args == nil {
		return agentUCRRecallRequest{}, false, nil
	}
	value := args["c"]
	if len(value) == 0 {
		return agentUCRRecallRequest{}, false, nil
	}
	var program string
	if json.Unmarshal(value, &program) != nil {
		return agentUCRRecallRequest{}, false, nil
	}
	lines := strings.Split(strings.TrimSpace(program), "\n")
	if len(lines)==0{return agentUCRRecallRequest{},false,nil}
	command:=strings.Fields(lines[0])
	if len(command)==0{return agentUCRRecallRequest{},false,nil}
	if command[0]=="recall"||command[0]=="pin"||command[0]=="unpin"||command[0]=="pins"{
		if err:=ucc.ValidateUniqueJSON(raw);err!=nil{return agentUCRRecallRequest{},true,fmt.Errorf("invalid recall/pin JSON: %w",err)}
	}
	if command[0]=="pin"||command[0]=="unpin"||command[0]=="pins"{
		request:=agentUCRRecallRequest{RefKind:agentJournalRecallKind,Operation:command[0]}
		if len(lines)!=1||len(args)!=1{return request,true,errors.New("pin operations require exactly one line and field c")}
		if command[0]=="pins"{
			if len(command)!=1{return request,true,errors.New("pins takes no arguments")}
			return request,true,nil
		}
		if len(command)!=2||len(command[1])!=65||command[1][0]!='J'{return request,true,errors.New("pin/unpin requires J plus full SHA256")}
		for _,ch:=range command[1][1:]{if !strings.ContainsRune("0123456789abcdef",ch){return request,true,errors.New("invalid journal digest")}}
		request.Ref=command[1][1:]
		return request,true,nil
	}
	if command[0]!="recall"{return agentUCRRecallRequest{},false,nil}
	if len(lines) != 1 || len(args) != 1 {
		return agentUCRRecallRequest{}, true, errors.New("recall requires exactly one line and field c")
	}
	fields := strings.Fields(lines[0])
	if len(fields) < 3 || fields[0] != "recall" {
		return agentUCRRecallRequest{}, true, errors.New("use recall Cn path start:end or recall Fn/Hn start:end")
	}
	var request agentUCRRecallRequest
	if strings.HasPrefix(fields[1],"J") {
		if len(fields)!=3||len(fields[1])!=65{return agentUCRRecallRequest{},true,errors.New("journal recall requires J plus full SHA256 and byte range")}
		for _,ch:=range fields[1][1:]{if !strings.ContainsRune("0123456789abcdef",ch){return agentUCRRecallRequest{},true,errors.New("invalid journal receipt digest")}}
		request.Ref,request.RefKind=fields[1][1:],agentJournalRecallKind
	} else if kind, _, ok := ucm.ParseRef(fields[1]); ok && kind == ucm.RefCollection {
		if len(fields) < 4 {
			return agentUCRRecallRequest{}, true, errors.New("collection recall requires C handle, exact path and range")
		}
		request.Collection = fields[1]
		request.RefKind = kind
		// Preserve exact spaces within a JSON-quoted path, not Fields joins.
		rest:=strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[0]),"recall"))
		rest=strings.TrimSpace(strings.TrimPrefix(rest,fields[1]))
		pathToken:=strings.TrimSpace(strings.TrimSuffix(rest,fields[len(fields)-1]))
		if strings.HasPrefix(pathToken,"\""){
			if json.Unmarshal([]byte(pathToken),&request.Path)!=nil{return request,true,errors.New("recall path must be one valid JSON-quoted string")}
		}else{
			if len(fields)!=4||strings.ContainsAny(pathToken,"\"\t "){return request,true,errors.New("recall path with spaces must be JSON-quoted")}
			request.Path=pathToken
		}
		request.Path=filepath.ToSlash(request.Path)
		if request.Path == "" || strings.HasPrefix(request.Path, "/") || strings.Contains(request.Path, "..") || strings.ContainsAny(request.Path, "\\\x00\r\n") {
			return agentUCRRecallRequest{}, true, errors.New("recall path must be project-relative")
		}
	} else if kind, _, ok := ucm.ParseRef(fields[1]); ok && kind == ucm.RefLog {
		if len(fields) != 3 {
			return agentUCRRecallRequest{}, true, errors.New("log recall requires L handle and range")
		}
		request.Ref, request.RefKind = fields[1], kind
	} else {
		ref, ok := uce.ParseRef(fields[1])
		if !ok || len(fields) != 3 || (ref.Kind != uce.RefFile && ref.Kind != uce.RefHandle) {
			return agentUCRRecallRequest{}, true, errors.New("snapshot recall requires verified F/H handle and range")
		}
		request.Ref, request.RefKind = fields[1], byte(ref.Kind)
	}
	rangeToken := fields[len(fields)-1]
	span := strings.Split(rangeToken, ":")
	if len(span) != 2 {
		return agentUCRRecallRequest{}, true, errors.New("recall range must be start:end")
	}
	start, e1 := strconv.Atoi(span[0])
	end, e2 := strconv.Atoi(span[1])
	maxSpan:=400
	if request.RefKind==agentJournalRecallKind{maxSpan=agentchat.JournalRecallMaxBytes-1}
	if e1 != nil || e2 != nil || start < 1 || end < start || end-start > maxSpan {
		return agentUCRRecallRequest{}, true, errors.New("recall range must be bounded and 1-based (lines for C/L/F/H, bytes for J)")
	}
	request.Start, request.End = start, end
	return request, true, nil
}

func agentUCRRecallByHandle(root string, identity patchtool.ProjectIdentity, scope ucm.Scope, request agentUCRRecallRequest) (string, bool, error) {
	store, err := ucm.OpenStore(root)
	if err != nil {
		return "", false, err
	}
	if request.RefKind == ucm.RefLog {
		handle, err := store.LookupHandle(scope, request.Ref)
		if err != nil || handle.Kind != ucm.RefLog || handle.CollectionID == "" || handle.ArchivePath == "" {
			return "", false, errors.New("log reference unavailable in bound collection scope")
		}
		var text string
		var partial bool
		if handle.ArtifactPath != "" {
			text, err = agentUCRReadExactZip(root, handle.ArtifactPath, identity, handle.CollectionID, handle.SHA256, func(z *zip.Reader, m ucr.Manifest, _ string) (string, error) {
				out, p, err := ucr.RecallReportExcerpt(z, m, handle.ActionIndex, handle.ArchivePath, request.Start, request.End, 16<<10)
				partial = p
				return out, err
			})
		} else {
			zipRel, err := agentUCRFindCollectionZip(root, identity, handle.CollectionID)
			if err != nil {
				return "", false, err
			}
			text, partial, err = agentUCRRecallReportFromZip(root, zipRel, identity, handle.ActionIndex, handle.ArchivePath, request.Start, request.End)
			return text, partial || handle.Status == "INCOMPLETE", err
		}
		return text, partial || !handle.Complete, err
	}
	if request.RefKind != 0 && request.RefKind != ucm.RefCollection {
		return "", false, errors.New("unsupported UCM recall reference")
	}
	handle, err := store.LookupHandle(scope, request.Collection)
	if err != nil || handle.Kind != ucm.RefCollection || handle.CollectionID == "" {
		return "", false, fmt.Errorf("collection handle unavailable in bound scope")
	}
	files, complete, err := store.CollectionFiles(scope, request.Collection)
	if err != nil || !complete {
		return "", false, errors.New("partial or unavailable collection cannot serve authoritative recall")
	}
	allowed := false
	for _, file := range files {
		if file.Path == request.Path {
			allowed = true
			break
		}
	}
	if !allowed {
		return "", false, errors.New("path is not present in the verified collection")
	}
	req := ucr.RecallRequest{Path: request.Path, Start: request.Start, End: request.End, MaxBytes: 16 << 10}
	if handle.ArtifactPath != "" {
		var partial bool
		text, err := agentUCRReadExactZip(root, handle.ArtifactPath, identity, handle.CollectionID, handle.SHA256, func(z *zip.Reader, m ucr.Manifest, _ string) (string, error) {
			out, p, err := ucr.RecallExcerpt(z, m, req)
			partial = p
			return out, err
		})
		return text, partial, err
	}
	zipRel, err := agentUCRFindCollectionZip(root, identity, handle.CollectionID)
	if err != nil {
		return "", false, err
	}
	return agentUCRRecallFromZip(root, zipRel, identity, req)
}

func agentUCRFindCollectionZip(root string, identity patchtool.ProjectIdentity, collectionID string) (string, error) {
	dir := filepath.Join(root, "artifacts", "patch_tool_code_collections")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	checked := 0
	found := ""
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".zip" || !strings.HasPrefix(entry.Name(), "CODE_COLLECTION_RESULT_") {
			continue
		}
		checked++
		if checked > 64 {
			return "", errors.New("collection artifact search limit exceeded")
		}
		rel := filepath.ToSlash(filepath.Join("artifacts", "patch_tool_code_collections", entry.Name()))
		if _, err := agentNativeCollectionManifest(root, rel, identity); err != nil {
			continue
		}
		path, err := agentNativeCollectionArtifactPath(root, rel, ".zip")
		if err != nil {
			continue
		}
		z, err := zip.OpenReader(path)
		if err != nil {
			continue
		}
		for _, member := range z.File {
			if member.Name != "COLLECTION_MANIFEST.json" || member.UncompressedSize64 > 1<<20 {
				continue
			}
			rc, openErr := member.Open()
			if openErr != nil {
				continue
			}
			raw, readErr := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
			_ = rc.Close()
			if readErr != nil || len(raw) > 1<<20 {
				continue
			}
			manifest, parseErr := ucr.ParseManifestJSON(raw)
			if parseErr == nil && manifest.RequestID == collectionID && manifest.ProjectIdentity.Key == identity.Key && manifest.ProjectIdentity.ID == identity.ID {
				if found != "" {
					_ = z.Close()
					return "", errors.New("collection ID maps to multiple verified artifacts")
				}
				found = rel
			}
		}
		_ = z.Close()
	}
	if found != "" {
		return found, nil
	}
	return "", errors.New("verified collection artifact expired or unavailable")
}

func agentUCRRecallReportFromZip(root, zipRel string, identity patchtool.ProjectIdentity, action int, archive string, start, end int) (string, bool, error) {
	if _, err := agentNativeCollectionManifest(root, zipRel, identity); err != nil {
		return "", false, err
	}
	path, err := agentNativeCollectionArtifactPath(root, zipRel, ".zip")
	if err != nil {
		return "", false, err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return "", false, err
	}
	defer z.Close()
	for _, entry := range z.File {
		if entry.Name != "COLLECTION_MANIFEST.json" || entry.UncompressedSize64 > 1<<20 {
			continue
		}
		rc, err := entry.Open()
		if err != nil {
			return "", false, err
		}
		raw, err := io.ReadAll(io.LimitReader(rc, (1<<20)+1))
		_ = rc.Close()
		if err != nil || len(raw) > 1<<20 {
			return "", false, errors.New("collection manifest read limit exceeded")
		}
		manifest, err := ucr.ParseManifestJSON(raw)
		if err != nil {
			return "", false, err
		}
		return ucr.RecallReportExcerpt(&z.Reader, manifest, action, archive, start, end, 16<<10)
	}
	return "", false, io.EOF
}

 // Return a bounded, actionable denial without leaking arbitrary filesystem
 // errors or encouraging a rerun of an already executed command.
func agentUCRRecallFailure(request agentUCRRecallRequest, err error)string{
 reason:="Historical reference or its verified artifact is unavailable in the current scope."
 next:="Do not retry the same handle unchanged. Use existing verified evidence or a different valid in-scope handle; if current source is needed, native COLLECT only the missing file/range."
 if err!=nil{
  switch err.Error(){
  case "recall start is outside the immutable snapshot", "start line beyond file":
   reason="Requested starting line is outside the immutable snapshot."
   next="Correct the 1-based line range using the same verified handle; no fresh COLLECT unless current source is required."
  case "requested lines exceed verified snapshot coverage":
   reason="Requested rows were not covered by the immutable snapshot."
   next="Recall only covered rows from the same handle, or native COLLECT the missing current range; do not invent source."
  case "path is not present in the verified collection":
   reason="The exact path is absent from this verified C collection."
   next="Use its actual listed path (quote spaces) or another verified C/F; collect only missing current source."
  case "partial or unavailable collection cannot serve authoritative recall":
   reason="Collection is partial or unavailable and cannot prove the requested historical rows."
  case "artifact too large for bounded recall":
   reason="Historical file exceeds the safe bounded artifact read limit."
   next="Do not retry smaller ranges on the same C artifact: its full verified member exceeds the read bound. Use an available F/H snapshot or targeted current COLLECT if current source is sufficient; otherwise inspect local History."
  case "collection artifact search limit exceeded":
   reason="Legacy artifact lookup exceeded its bounded search limit."
   next="Use a different exact verified artifact handle or local Patch Tool History; do not rerun a completed command to recreate a receipt."
  case "collection ID maps to multiple verified artifacts":
   reason="Collection ID is ambiguous across multiple verified artifacts."
   next="Use an exact different bound handle or inspect native History; do not guess the artifact."
  }
 }
 if request.RefKind==byte(ucm.RefLog){next+=" For historical command evidence inspect the existing native receipt/History; never rerun a completed or UNKNOWN command solely to recover output."}
 return runCollectionDiagnostic("UCR_RECALL_UNAVAILABLE",reason+" No new native operation ran. "+next,false)
}
